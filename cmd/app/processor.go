package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"excel-to-pdf-label/internal/generator"
	"excel-to-pdf-label/internal/model"
	"excel-to-pdf-label/internal/reader"
)

type progressUpdate struct {
	Phase            string
	Message          string
	BatchesCompleted int
	OrdersProcessed  int
	ChunksCompleted  int
	LastChunkPages   int
}

type workbookProcessor func(
	inputPath string,
	outputDirectory string,
	orderChunkSize int,
	pdfChunkPages int,
	onProgress func(progressUpdate),
) (orders int, chunks int, err error)

func processWorkbook(inputPath, outputDirectory string, orderChunkSize, pdfChunkPages int) (int, int, error) {
	return processWorkbookWithProgress(inputPath, outputDirectory, orderChunkSize, pdfChunkPages, nil)
}

func processWorkbookWithProgress(
	inputPath string,
	outputDirectory string,
	orderChunkSize int,
	pdfChunkPages int,
	onProgress func(progressUpdate),
) (int, int, error) {
	if orderChunkSize < 1 {
		return 0, 0, fmt.Errorf("chunk-rows harus lebih besar dari nol")
	}
	if pdfChunkPages < 1 {
		return 0, 0, fmt.Errorf("chunk-pages harus lebih besar dari nol")
	}

	if err := os.MkdirAll(outputDirectory, 0o755); err != nil {
		return 0, 0, fmt.Errorf("create output directory %q: %w", outputDirectory, err)
	}

	log.Printf("Mulai memproses %q (chunk-rows=%d, chunk-pages=%d, output=%q)", inputPath, orderChunkSize, pdfChunkPages, outputDirectory)

	orderCount := 0
	orderBatchCount := 0
	outletGroups := make(map[string][]model.Order)
	outletOrder := make([]string, 0)

	report := func(phase, message string, lastPages int, chunksCompleted int) {
		if onProgress != nil {
			onProgress(progressUpdate{
				Phase:            phase,
				Message:          message,
				BatchesCompleted: orderBatchCount,
				OrdersProcessed:  orderCount,
				ChunksCompleted:  chunksCompleted,
				LastChunkPages:   lastPages,
			})
		}
	}

	err := reader.ReadOrderChunks(inputPath, orderChunkSize, func(orders []model.Order) error {
		orderBatchCount++
		log.Printf("Batch order #%d: membuat label dari %d order (batch sebelumnya selesai: %d order)", orderBatchCount, len(orders), orderCount)
		for _, o := range orders {
			outlet := strings.TrimSpace(o.NamaOutlet)
			if outlet == "" {
				outlet = "Tanpa Outlet"
			}
			if _, ok := outletGroups[outlet]; !ok {
				outletOrder = append(outletOrder, outlet)
			}
			outletGroups[outlet] = append(outletGroups[outlet], o)
		}
		orderCount += len(orders)
		log.Printf("Batch order #%d selesai: %d order diproses, total %d", orderBatchCount, len(orders), orderCount)
		report("processing", fmt.Sprintf("Batch #%d selesai", orderBatchCount), 0, 0)
		return nil
	})
	if err != nil {
		return orderCount, 0, err
	}
	if len(outletGroups) == 0 {
		return 0, 0, fmt.Errorf("tidak ada order valid untuk dibuatkan label")
	}

	// ponytail: grouping di-memory; upgrade ke streaming per-outlet dengan temp dir jika outlet jutaan.
	publishedPaths := make([]string, 0, len(outletOrder))
	pdfChunkCount := 0

	for _, outlet := range outletOrder {
		orders := outletGroups[outlet]
		safeFolder := generator.SanitizeFilename(outlet)
		targetDir := filepath.Join(outputDirectory, safeFolder)
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			cleanupErr := removePublishedChunks(publishedPaths)
			return orderCount, pdfChunkCount, errors.Join(fmt.Errorf("create outlet directory %q: %w", targetDir, err), cleanupErr)
		}

		safeOutlet := generator.SanitizeFilename(outlet)
		fname := fmt.Sprintf("labels-%s.pdf", safeOutlet)
		// handle collision after sanitization (scoped to outlet folder)
		checkPath := filepath.Join(targetDir, fname)
		if _, err := os.Stat(checkPath); err == nil {
			ext := filepath.Ext(fname)
			baseName := strings.TrimSuffix(fname, ext)
			for i := 2; ; i++ {
				candidate := fmt.Sprintf("%s-%d%s", baseName, i, ext)
				candidatePath := filepath.Join(targetDir, candidate)
				if _, err := os.Stat(candidatePath); os.IsNotExist(err) {
					fname = candidate
					break
				}
			}
		}

		outputPath := filepath.Join(targetDir, fname)
		// Write one PDF containing all cartons of this outlet (all SOs merged)
		// Reuse generator.GeneratePDF which handles per-order carton expansion with per-row numbering
		if err := generator.GeneratePDF(orders, outputPath); err != nil {
			cleanupErr := removePublishedChunks(publishedPaths)
			return orderCount, pdfChunkCount, errors.Join(fmt.Errorf("generate PDF for outlet %q: %w", outlet, err), cleanupErr)
		}
		publishedPaths = append(publishedPaths, outputPath)
		pdfChunkCount++
		// count pages for progress: sum QTY CTN across orders in group
		pagesCount := 0
		for _, o := range orders {
			if n, err := parseQtyCTN(o.QtyCTN); err == nil {
				pagesCount += n
			}
		}
		log.Printf("PDF untuk outlet %q selesai: %d halaman -> %q", outlet, pagesCount, outputPath)
		report("generating", fmt.Sprintf("PDF outlet %s selesai", outlet), pagesCount, pdfChunkCount)
	}

	log.Printf("Semua PDF selesai: %d file disimpan di %q", pdfChunkCount, outputDirectory)
	report("complete", "Selesai", 0, pdfChunkCount)

	return orderCount, pdfChunkCount, nil
}

func parseQtyCTN(s string) (int, error) {
	s = strings.TrimSpace(s)
	// reuse same logic as generator.parseCartonCount but local to avoid import cycle
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			// allow float like "2.0" — fallback to parse via fmt
			var f float64
			if _, err := fmt.Sscanf(s, "%f", &f); err == nil {
				return int(f), nil
			}
			return 0, fmt.Errorf("invalid QTY CTN")
		}
	}
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return 0, err
	}
	return n, nil
}

func removePublishedChunks(paths []string) error {
	var cleanupErr error
	for _, path := range paths {
		if err := os.Remove(path); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove partially published chunk %q: %w", path, err))
		}
	}
	return cleanupErr
}
