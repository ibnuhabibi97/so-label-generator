package main

import (
	"fmt"
	"os"
	"strings"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestProcessWorkbookWithProgressReportsBatchAndChunkProgress(t *testing.T) {
	tmpDir := t.TempDir()
	workbookPath := filepath.Join(tmpDir, "test.xlsx")
	createTestWorkbook(t, workbookPath, 3)

	var updates []progressUpdate
	onProgress := func(p progressUpdate) {
		updates = append(updates, p)
	}

	orders, chunks, err := processWorkbookWithProgress(workbookPath, tmpDir, 2, 1, onProgress)
	if err != nil {
		t.Fatalf("processWorkbookWithProgress failed: %v", err)
	}

	if orders != 3 {
		t.Errorf("expected 3 orders, got %d", orders)
	}
	if chunks != 3 {
		t.Errorf("expected 3 chunks, got %d", chunks)
	}

	if len(updates) == 0 {
		t.Fatal("expected progress updates, got none")
	}

	lastUpdate := updates[len(updates)-1]
	if lastUpdate.OrdersProcessed != 3 {
		t.Errorf("last update: expected 3 orders, got %d", lastUpdate.OrdersProcessed)
	}
	if lastUpdate.ChunksCompleted != 3 {
		t.Errorf("last update: expected 3 chunks, got %d", lastUpdate.ChunksCompleted)
	}
}

func createTestWorkbook(t *testing.T, path string, rows int) {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Sheet1"
	headers := []string{"entitas", "no_so", "tgl_so", "NAMA OUTLET", "PRODUK", "PACK/CTN", "QTY KIRIM", "QTY CTN"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheet, cell, h)
	}

	for i := 0; i < rows; i++ {
		row := []interface{}{
			"ENT1",
			fmt.Sprintf("SO-%d", i),
			"2023-01-01",
			"OUTLET1",
			"PROD1",
			10,
			20,
			1,
		}
		for j, val := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+2)
			f.SetCellValue(sheet, cell, val)
		}
	}

	if err := f.SaveAs(path); err != nil {
		t.Fatalf("failed to save test workbook: %v", err)
	}
}

func TestProcessWorkbookGroupsByNoSO(t *testing.T) {
	tmpDir := t.TempDir()
	wb := filepath.Join(tmpDir, "test.xlsx")
	createGroupedWorkbook(t, wb, []groupRow{
		{noSO: "SO-A", outlet: "Toko A", qtyCTN: "1"},
		{noSO: "SO-A", outlet: "Toko A", qtyCTN: "1"},
		{noSO: "SO-B", outlet: "Toko B", qtyCTN: "1"},
	})
	outDir := filepath.Join(tmpDir, "out")
	orders, chunks, err := processWorkbookWithProgress(wb, outDir, 2, 1000, nil)
	if err != nil {
		t.Fatalf("processWorkbookWithProgress: %v", err)
	}
	if orders != 3 {
		t.Errorf("orders %d want 3", orders)
	}
	if chunks != 2 {
		t.Errorf("chunks %d want 2 (1 per SO)", chunks)
	}
	entries, _ := os.ReadDir(outDir)
	if len(entries) != 2 {
		t.Fatalf("files %d want 2, got %v", len(entries), entries)
	}
	names := []string{entries[0].Name(), entries[1].Name()}
	for _, n := range names {
		if !strings.HasPrefix(n, "labels-") || !strings.HasSuffix(n, ".pdf") {
			t.Errorf("name %q should be labels-*.pdf", n)
		}
	}
	foundA, foundB := false, false
	for _, n := range names {
		if strings.Contains(n, "SO-A") && strings.Contains(n, "Toko A") {
			foundA = true
		}
		if strings.Contains(n, "SO-B") && strings.Contains(n, "Toko B") {
			foundB = true
		}
	}
	if !foundA || !foundB {
		t.Errorf("names %v should contain SO-A/Toko_A and SO-B/Toko B", names)
	}
}

type groupRow struct{ noSO, outlet, qtyCTN string }

func createGroupedWorkbook(t *testing.T, path string, rows []groupRow) {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Sheet1"
	headers := []string{"entitas", "no_so", "tgl_so", "NAMA OUTLET", "PRODUK", "PACK/CTN", "QTY KIRIM", "QTY CTN"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheet, cell, h)
	}
	for i, r := range rows {
		row := []interface{}{"ENT1", r.noSO, "2023-01-01", r.outlet, "PROD1", 10, 20, r.qtyCTN}
		for j, v := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+2)
			f.SetCellValue(sheet, cell, v)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("save workbook: %v", err)
	}
}
