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
	temporaryDirectory, err := os.MkdirTemp(outputDirectory, ".so-label-generator-*")
	if err != nil {
		return 0, 0, fmt.Errorf("create temporary directory in %q: %w", outputDirectory, err)
	}
	defer os.RemoveAll(temporaryDirectory)
	runID := strings.TrimPrefix(filepath.Base(temporaryDirectory), ".so-label-generator-")

	log.Printf("Mulai memproses %q (chunk-rows=%d, chunk-pages=%d, output=%q)", inputPath, orderChunkSize, pdfChunkPages, outputDirectory)
	
	orderCount := 0
	pdfChunkCount := 0
	orderBatchCount := 0
	var chunkPaths []string

	report := func(phase, message string, lastPages int) {
		if onProgress != nil {
			onProgress(progressUpdate{
				Phase:            phase,
				Message:          message,
				BatchesCompleted: orderBatchCount,
				OrdersProcessed:  orderCount,
				ChunksCompleted:  pdfChunkCount,
				LastChunkPages:   lastPages,
			})
		}
	}

	err = reader.ReadOrderChunks(inputPath, orderChunkSize, func(orders []model.Order) error {
		orderBatchCount++
		log.Printf("Batch order #%d: membuat label dari %d order (batch sebelumnya selesai: %d order)", orderBatchCount, len(orders), orderCount)
		
		batchDirectory := filepath.Join(temporaryDirectory, fmt.Sprintf("batch-%06d", orderBatchCount))
		paths, err := generator.GeneratePDFChunks(orders, batchDirectory, pdfChunkPages, func(chunkNumber, pageCount int) {
			pdfChunkCount++
			log.Printf("PDF chunk #%d selesai: %d halaman", pdfChunkCount, pageCount)
			report("generating", fmt.Sprintf("PDF chunk #%d selesai", pdfChunkCount), pageCount)
		})
		if err != nil {
			return err
		}
		chunkPaths = append(chunkPaths, paths...)
		orderCount += len(orders)
		log.Printf("Batch order #%d selesai: %d order diproses, total %d", orderBatchCount, len(orders), orderCount)
		report("processing", fmt.Sprintf("Batch #%d selesai", orderBatchCount), 0)
		return nil
	})
	if err != nil {
		return orderCount, pdfChunkCount, err
	}
	if len(chunkPaths) == 0 {
		return 0, 0, fmt.Errorf("tidak ada order valid untuk dibuatkan label")
	}

	report("packaging", "Menyimpan file PDF...", 0)
	publishedPaths := make([]string, 0, len(chunkPaths))
	for index, chunkPath := range chunkPaths {
		outputPath := filepath.Join(outputDirectory, fmt.Sprintf("labels-%s-%06d.pdf", runID, index+1))
		if err := os.Rename(chunkPath, outputPath); err != nil {
			cleanupErr := removePublishedChunks(publishedPaths)
			return orderCount, pdfChunkCount, errors.Join(
				fmt.Errorf("move PDF chunk %q to output directory: %w", chunkPath, err),
				cleanupErr,
			)
		}
		publishedPaths = append(publishedPaths, outputPath)
		log.Printf("PDF chunk #%d disimpan: %q", index+1, outputPath)
	}
	
	log.Printf("Semua PDF chunk selesai: %d file disimpan di %q", pdfChunkCount, outputDirectory)
	report("complete", "Selesai", 0)
	
	return orderCount, pdfChunkCount, nil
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
