package main

import (
	"fmt"
	"os"
	"strings"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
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
	if chunks != 1 {
		t.Errorf("expected 1 chunk (satu outlet), got %d", chunks)
	}

	if len(updates) == 0 {
		t.Fatal("expected progress updates, got none")
	}

	lastUpdate := updates[len(updates)-1]
	if lastUpdate.OrdersProcessed != 3 {
		t.Errorf("last update: expected 3 orders, got %d", lastUpdate.OrdersProcessed)
	}
	if lastUpdate.ChunksCompleted != 1 {
		t.Errorf("last update: expected 1 chunk, got %d", lastUpdate.ChunksCompleted)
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

func TestProcessWorkbookGroupsByOutlet(t *testing.T) {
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
		t.Errorf("chunks %d want 2 (1 per outlet)", chunks)
	}
	entries, _ := os.ReadDir(outDir)
	if len(entries) != 2 {
		t.Fatalf("outlet folders %d want 2, got %v", len(entries), entries)
	}
	// find PDFs in subfolders
	var names []string
	filepath.WalkDir(outDir, func(path string, d os.DirEntry, err error) error {
		if !d.IsDir() && strings.HasSuffix(path, ".pdf") {
			names = append(names, d.Name())
		}
		return nil
	})
	if len(names) != 2 {
		t.Fatalf("files %d want 2, got %v", len(names), names)
	}
	for _, n := range names {
		if !strings.HasPrefix(n, "labels-") || !strings.HasSuffix(n, ".pdf") {
			t.Errorf("name %q should be labels-*.pdf", n)
		}
	}
	foundA, foundB := false, false
	for _, n := range names {
		if n == "labels-Toko A.pdf" {
			foundA = true
		}
		if n == "labels-Toko B.pdf" {
			foundB = true
		}
	}
	if !foundA || !foundB {
		t.Errorf("names %v should contain labels-Toko A.pdf and labels-Toko B.pdf (satu file per outlet)", names)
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

func TestProcessWorkbookGroupsAcrossBatches(t *testing.T) {
	tmpDir := t.TempDir()
	wb := filepath.Join(tmpDir, "test.xlsx")
	// SO-X appears in batch 1 and batch 2 (chunkRows=2 forces split)
	createGroupedWorkbook(t, wb, []groupRow{
		{noSO: "SO-X", outlet: "Toko X", qtyCTN: "1"},
		{noSO: "SO-Y", outlet: "Toko Y", qtyCTN: "1"},
		{noSO: "SO-X", outlet: "Toko X", qtyCTN: "1"},
	})
	outDir := filepath.Join(tmpDir, "out")
	orders, chunks, err := processWorkbookWithProgress(wb, outDir, 2, 1000, nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if orders != 3 || chunks != 2 {
		t.Errorf("orders %d chunks %d want 3, 2", orders, chunks)
	}
	entries, _ := os.ReadDir(outDir)
	if len(entries) != 2 {
		t.Fatalf("files %d want 2", len(entries))
	}
}

func TestProcessWorkbookSanitizesFilenameCollision(t *testing.T) {
	tmpDir := t.TempDir()
	wb := filepath.Join(tmpDir, "test.xlsx")
	createGroupedWorkbook(t, wb, []groupRow{
		{noSO: "SO-1", outlet: "a/b", qtyCTN: "1"},
		{noSO: "SO-2", outlet: "a:b", qtyCTN: "1"},
	})
	outDir := filepath.Join(tmpDir, "out")
	_, chunks, err := processWorkbookWithProgress(wb, outDir, 10, 1000, nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if chunks != 2 {
		t.Errorf("chunks %d want 2", chunks)
	}
	// should have 1 outlet folder (a/b dan a:b tersanitasi ke folder yang sama)
	entries, _ := os.ReadDir(outDir)
	if len(entries) != 1 {
		t.Fatalf("outlet folders %d want 1, got %v", len(entries), entries)
	}
	// find PDFs in subfolders
	names := map[string]bool{}
	filepath.WalkDir(outDir, func(path string, d os.DirEntry, err error) error {
		if !d.IsDir() && strings.HasSuffix(path, ".pdf") {
			names[d.Name()] = true
		}
		return nil
	})
	if len(names) != 2 {
		t.Errorf("collision not resolved, names %v", names)
	}
	if _, ok := names["labels-a_b.pdf"]; !ok {
		t.Errorf("expected labels-a_b.pdf in %v", names)
	}
	// second should have suffix -2
	foundSuffix := false
	for n := range names {
		if n == "labels-a_b-2.pdf" {
			foundSuffix = true
		}
	}
	if !foundSuffix {
		t.Errorf("expected collision suffix -2 in %v", names)
	}
}

func TestProcessWorkbookEmptyOutletFallback(t *testing.T) {
	tmpDir := t.TempDir()
	wb := filepath.Join(tmpDir, "test.xlsx")
	createGroupedWorkbook(t, wb, []groupRow{
		{noSO: "SO-EMPTY", outlet: "", qtyCTN: "1"},
	})
	outDir := filepath.Join(tmpDir, "out")
	_, chunks, err := processWorkbookWithProgress(wb, outDir, 10, 1000, nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if chunks != 1 {
		t.Errorf("chunks %d want 1", chunks)
	}
	entries, _ := os.ReadDir(outDir)
	if len(entries) != 1 || entries[0].Name() != "Tanpa Outlet" {
		t.Errorf("fallback folder got %v want Tanpa Outlet", entries[0].Name())
	}
	// check file inside folder
	fname := filepath.Join(outDir, "Tanpa Outlet", "labels-Tanpa Outlet.pdf")
	if _, err := os.Stat(fname); err != nil {
		t.Errorf("expected PDF in Tanpa Outlet folder, got error: %v", err)
	}
}

func TestProcessWorkbookLargeSOStaysOneFile(t *testing.T) {
	tmpDir := t.TempDir()
	wb := filepath.Join(tmpDir, "test.xlsx")
	// 1 SO dengan chunk-pages kecil tetap 1 PDF (tidak split 1000 hal)
	createGroupedWorkbook(t, wb, []groupRow{
		{noSO: "SO-BIG", outlet: "Toko Big", qtyCTN: "10"},
		{noSO: "SO-BIG", outlet: "Toko Big", qtyCTN: "5"},
	})
	outDir := filepath.Join(tmpDir, "out")
	_, chunks, err := processWorkbookWithProgress(wb, outDir, 10, 1, nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if chunks != 1 {
		t.Errorf("chunks %d want 1 (no split meski chunk-pages=1)", chunks)
	}
	entries, _ := os.ReadDir(outDir)
	if len(entries) != 1 {
		t.Fatalf("files %d want 1", len(entries))
	}
	pdfs := pdfPaths(t, outDir)
	if len(pdfs) != 1 {
		t.Fatalf("pdfs %d want 1", len(pdfs))
	}
	pages, err := api.PageCountFile(pdfs[0])
	if err != nil {
		t.Fatalf("page count: %v", err)
	}
	if pages != 15 {
		t.Errorf("pages %d want 15", pages)
	}
}

func TestProcessWorkbookOneOutletOneFile(t *testing.T) {
	tmpDir := t.TempDir()
	wb := filepath.Join(tmpDir, "test.xlsx")
	createGroupedWorkbook(t, wb, []groupRow{
		{noSO: "SO-A", outlet: "Toko A", qtyCTN: "2"},
		{noSO: "SO-B", outlet: "Toko A", qtyCTN: "3"},
	})
	outDir := filepath.Join(tmpDir, "out")
	_, chunks, err := processWorkbookWithProgress(wb, outDir, 10, 1000, nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if chunks != 1 {
		t.Fatalf("chunks %d want 1 (satu outlet satu file)", chunks)
	}
	var pdfs []string
	filepath.WalkDir(outDir, func(path string, d os.DirEntry, err error) error {
		if !d.IsDir() && strings.HasSuffix(path, ".pdf") {
			pdfs = append(pdfs, path)
		}
		return nil
	})
	if len(pdfs) != 1 {
		t.Fatalf("pdfs %d want 1, got %v", len(pdfs), pdfs)
	}
	pages, err := api.PageCountFile(pdfs[0])
	if err != nil {
		t.Fatalf("page count: %v", err)
	}
	if pages != 5 {
		t.Errorf("pages %d want 5 (2+3 CTN satu outlet)", pages)
	}
}

func pdfPaths(t *testing.T, outDir string) []string {
	t.Helper()
	var pdfs []string
	if err := filepath.WalkDir(outDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(strings.ToLower(d.Name()), ".pdf") {
			pdfs = append(pdfs, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk outDir: %v", err)
	}
	return pdfs
}
