package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"
)

const (
	defaultOrderChunkSize = 1000
	defaultPDFChunkPages  = 1000
)

func main() {
	port := flag.Int("port", 8080, "port untuk server lokal (hanya 127.0.0.1)")
	flag.Parse()

	manager := newJobManager(processWorkbookWithProgress, createZIPArchive, defaultOrderChunkSize, defaultPDFChunkPages)
	handler := newHTTPHandler(manager)

	ln, err := listenLocal(*port)
	if err != nil {
		log.Fatalf("Gagal memulai server: %v", err)
	}
	defer ln.Close()

	url := fmt.Sprintf("http://%s", ln.Addr().String())
	fmt.Printf("Server berjalan di %s\n", url)
	log.Printf("Server berjalan di %s", url)

	if err := browserOpen(url); err != nil {
		log.Printf("Gagal membuka browser: %v — buka manual di %s", err, url)
		fmt.Printf("Gagal membuka browser: %v — buka manual di %s\n", err, url)
	}

	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			manager.cleanupExpired(time.Now())
		}
	}()

	if err := http.Serve(ln, handler); err != nil {
		log.Fatalf("Server berhenti: %v", err)
	}
}
