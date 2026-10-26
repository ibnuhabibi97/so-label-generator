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
	
	// Group by Date first, then Outlet
	dateGroups := make(map[string]map[string][]model.Order)
	dateOrder := make([]string, 0)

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
		for _, o := range orders {
			date := strings.TrimSpace(o.TglSO)
			if date == "" {
				date = "tanpa_tanggal"
			}
			outlet := strings.TrimSpace(o.NamaOutlet)
			if outlet == "" {
				outlet = "Tanpa Outlet"
			}

			if _, ok := dateGroups[date]; !ok {
				dateOrder = append(dateOrder, date)
				dateGroups[date] = make(map[string][]model.Order)
			}
			dateGroups[date][outlet] = append(dateGroups[date][outlet], o)
		}
		orderCount += len(orders)
		report("processing", fmt.Sprintf("Batch #%d selesai", orderBatchCount), 0, 0)
		return nil
	})
	if err != nil {
		return orderCount, 0, err
	}
	if len(dateGroups) == 0 {
		return 0, 0, fmt.Errorf("tidak ada order valid untuk dibuatkan label")
	}

	publishedPaths := make([]string, 0)
	pdfChunkCount := 0

	for _, date := range dateOrder {
		outletsMap := dateGroups[date]
		
		// Collect and sort outlet names to maintain deterministic order (optional but good)
		outletNames := make([]string, 0, len(outletsMap))
		for name := range outletsMap {
			outletNames = append(outletNames, name)
		}

		targetDir := filepath.Join(outputDirectory, generator.SanitizeFilename(date))
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			cleanupErr := removePublishedChunks(publishedPaths)
			return orderCount, pdfChunkCount, errors.Join(fmt.Errorf("create date directory %q: %w", targetDir, err), cleanupErr)
		}

		for _, outlet := range outletNames {
			orders := outletsMap[outlet]
			safeOutlet := generator.SanitizeFilename(outlet)
			safeDate := generator.SanitizeFilename(date)
			fname := fmt.Sprintf("labels-%s-%s.pdf", safeOutlet, safeDate)
			outputPath := filepath.Join(targetDir, fname)
			
			// handle collision
			if _, err := os.Stat(outputPath); err == nil {
				ext := filepath.Ext(fname)
				baseName := strings.TrimSuffix(fname, ext)
				for i := 2; ; i++ {
					candidate := fmt.Sprintf("%s-%d%s", baseName, i, ext)
					candidatePath := filepath.Join(targetDir, candidate)
					if _, err := os.Stat(candidatePath); os.IsNotExist(err) {
						outputPath = candidatePath
						break
					}
				}
			}

			if err := generator.GeneratePDF(orders, outputPath); err != nil {
				cleanupErr := removePublishedChunks(publishedPaths)
				return orderCount, pdfChunkCount, errors.Join(fmt.Errorf("generate PDF for %q on %q: %w", outlet, date, err), cleanupErr)
			}
			publishedPaths = append(publishedPaths, outputPath)
			pdfChunkCount++
			
			pagesCount := 0
			for _, o := range orders {
				if n, err := parseQtyCTN(o.QtyCTN); err == nil {
					pagesCount += n
				}
			}
			log.Printf("PDF %s - %s selesai: %d halaman -> %q", outlet, date, pagesCount, outputPath)
			report("generating", fmt.Sprintf("PDF %s - %s selesai", outlet, date), pagesCount, pdfChunkCount)
		}
	}

	log.Printf("Semua PDF selesai: %d file disimpan", pdfChunkCount)
	report("complete", "Selesai", 0, pdfChunkCount)
	return orderCount, pdfChunkCount, nil
}

func parseQtyCTN(s string) (int, error) {
	s = strings.TrimSpace(s)
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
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
