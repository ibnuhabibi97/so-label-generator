package generator

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"excel-to-pdf-label/internal/model"
)

func TestGeneratePDFCreatesLabelsForEachCarton(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "nested", "labels.pdf")
	orders := []model.Order{{
		Entitas:    "SSB DC Pusat",
		NoSO:       "SO-123456",
		TglSO:      "2026-10-05",
		NamaOutlet: "C-MADU",
		Produk:     "SATE BRUTU",
		QtyKirim:   "25",
		QtyCTN:     "2.0",
	}}

	if err := GeneratePDF(orders, outputPath); err != nil {
		t.Fatalf("GeneratePDF() error = %v", err)
	}

	pdf, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(pdf), "%PDF-") {
		t.Fatalf("output does not look like a PDF: %q", pdf[:min(len(pdf), 10)])
	}
	pageCount := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(pdf, -1))
	if pageCount != 2 {
		t.Errorf("PDF contains %d pages, want 2 carton labels", pageCount)
	}
	if !regexp.MustCompile(`/MediaBox\s*\[\s*0\s+0\s+595(?:\.\d+)?\s+841(?:\.\d+)?\s*\]`).Match(pdf) {
		t.Error("PDF page size is not A4 portrait")
	}
}

func TestGeneratePDFRejectsInvalidCartonCount(t *testing.T) {
	err := GeneratePDF([]model.Order{{NoSO: "SO-123", QtyCTN: "1.5"}}, filepath.Join(t.TempDir(), "labels.pdf"))
	if err == nil || !strings.Contains(err.Error(), "expected a whole number") {
		t.Fatalf("GeneratePDF() error = %v, want invalid carton-count error", err)
	}
}

func TestFormatLabelDate(t *testing.T) {
	formatted, err := formatLabelDate("2026-10-05")
	if err != nil {
		t.Fatalf("formatLabelDate() error = %v", err)
	}
	if formatted != "05/10/2026" {
		t.Errorf("formatLabelDate() = %q, want %q", formatted, "05/10/2026")
	}
}

func TestFormatLabelDateRejectsInvalidDate(t *testing.T) {
	if _, err := formatLabelDate("not-a-date"); err == nil {
		t.Fatal("formatLabelDate() error = nil, want an error for an invalid date")
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"SO/1": "SO_1",
		`a\b:c*d?e"f<g>h|i`: "a_b_c_d_e_f_g_h_i",
		"  hello  ": "hello",
		"": "_",
		"   ": "_",
		"SO-A": "SO-A",
	}
	for in, want := range cases {
		got := SanitizeFilename(in)
		if got != want {
			t.Errorf("SanitizeFilename(%q)=%q want %q", in, got, want)
		}
	}
}
