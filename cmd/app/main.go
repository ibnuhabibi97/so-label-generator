package main

import (
	"flag"
	"fmt"
	"log"

	"excel-to-pdf-label/internal/generator"
	"excel-to-pdf-label/internal/reader"
)

func main() {
	inputPath := flag.String("input", "storage/input/rekap.xlsx", "path to the input Excel workbook")
	outputPath := flag.String("output", "storage/output/labels.pdf", "path to the generated labels PDF")
	flag.Parse()

	orders, err := reader.ReadOrders(*inputPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := generator.GeneratePDF(orders, *outputPath); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("PDF label berhasil dibuat: %s (%d order)\n", *outputPath, len(orders))
}
