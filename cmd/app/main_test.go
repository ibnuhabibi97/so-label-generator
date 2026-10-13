package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/xuri/excelize/v2"
)

func TestProcessWorkbookWritesPDFChunksToOutputDirectory(t *testing.T) {
	inputPath := filepath.Join(t.TempDir(), "orders.xlsx")
	outputDirectory := filepath.Join(t.TempDir(), "output")
	file := excelize.NewFile()

	headers := []interface{}{
		"entitas", "no_so", "tgl_so", "NAMA OUTLET", "PRODUK",
		"PACK/CTN", "QTY KIRIM", "QTY CTN",
	}
	if err := file.SetSheetRow("Sheet1", "A1", &headers); err != nil {
		t.Fatal(err)
	}
	orderRows := [][]interface{}{
		{"PT", "SO-001", "2026-10-05", "Toko 1", "Produk", "12", "25", "1"},
		{"PT", "SO-002", "2026-10-05", "Toko 2", "Produk", "12", "25", "2"},
		{"PT", "SO-003", "2026-10-05", "Toko 3", "Produk", "12", "25", "1"},
	}
	for i, values := range orderRows {
		if err := file.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+2), &values); err != nil {
			t.Fatal(err)
		}
	}
	if err := file.SaveAs(inputPath); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	var progress bytes.Buffer
	originalLogWriter := log.Writer()
	log.SetOutput(&progress)
	t.Cleanup(func() {
		log.SetOutput(originalLogWriter)
	})
	orders, chunks, err := processWorkbook(inputPath, outputDirectory, 2, 2)
	if err != nil {
		t.Fatalf("processWorkbook() error = %v", err)
	}
	if orders != 3 || chunks != 3 {
		t.Errorf("processWorkbook() = (%d orders, %d chunks), want (3, 3)", orders, chunks)
	}

	entries, err := os.ReadDir(outputDirectory)
	if err != nil {
		t.Fatalf("read output directory: %v", err)
	}
	if len(entries) != chunks {
		t.Fatalf("output directory contains %d entries, want %d outlet folders", len(entries), chunks)
	}
	totalPages := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			t.Errorf("output entry %q should be an outlet folder", entry.Name())
			continue
		}
		pdfs, err := filepath.Glob(filepath.Join(outputDirectory, entry.Name(), "*.pdf"))
		if err != nil || len(pdfs) != 1 {
			t.Errorf("outlet folder %q should contain 1 PDF, got %v", entry.Name(), pdfs)
			continue
		}
		path := pdfs[0]
		pageCount, err := api.PageCountFile(path)
		if err != nil {
			t.Fatalf("count pages in chunk %q: %v", entry.Name(), err)
		}
		totalPages += pageCount
		dimensions, err := api.PageDimsFile(path)
		if err != nil {
			t.Fatalf("read chunk %q page dimensions: %v", entry.Name(), err)
		}
		if len(dimensions) == 0 || dimensions[0].Width < 595 || dimensions[0].Width > 596 || dimensions[0].Height < 841 || dimensions[0].Height > 842 {
			t.Errorf("chunk %q dimensions = %v, want A4 portrait", entry.Name(), dimensions)
		}
	}
	if totalPages != 4 {
		t.Errorf("PDF chunks contain %d pages, want 4 total", totalPages)
	}
	for _, want := range []string{
		"Mulai memproses",
		"Batch order #1",
		"PDF untuk outlet",
		"Semua PDF selesai",
	} {
		if !strings.Contains(progress.String(), want) {
			t.Errorf("progress log does not contain %q:\n%s", want, progress.String())
		}
	}
	if strings.Contains(progress.String(), "Menggabungkan") {
		t.Errorf("progress log unexpectedly contains merge step:\n%s", progress.String())
	}
}

func TestProcessWorkbookAppendsUniqueChunksOnRepeatedRuns(t *testing.T) {
	inputPath := filepath.Join(t.TempDir(), "orders.xlsx")
	outputDirectory := filepath.Join(t.TempDir(), "output")
	file := excelize.NewFile()
	headers := []interface{}{
		"entitas", "no_so", "tgl_so", "NAMA OUTLET", "PRODUK",
		"PACK/CTN", "QTY KIRIM", "QTY CTN",
	}
	if err := file.SetSheetRow("Sheet1", "A1", &headers); err != nil {
		t.Fatal(err)
	}
	order := []interface{}{"PT", "SO-001", "2026-10-05", "Toko 1", "Produk", "12", "25", "1"}
	if err := file.SetSheetRow("Sheet1", "A2", &order); err != nil {
		t.Fatal(err)
	}
	if err := file.SaveAs(inputPath); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	for run := 0; run < 2; run++ {
		if _, _, err := processWorkbook(inputPath, outputDirectory, 1, 1); err != nil {
			t.Fatalf("processWorkbook() run %d error = %v", run+1, err)
		}
	}
	entries, err := os.ReadDir(outputDirectory)
	if err != nil {
		t.Fatalf("read output directory: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("output directory contains %d entries, want 1 outlet folder from 2 runs", len(entries))
	}
	pdfs, err := filepath.Glob(filepath.Join(outputDirectory, entries[0].Name(), "*.pdf"))
	if err != nil || len(pdfs) != 2 {
		t.Fatalf("outlet folder should contain 2 PDFs from 2 runs, got %v", pdfs)
	}
}
