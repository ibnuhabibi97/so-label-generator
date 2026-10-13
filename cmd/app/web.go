package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

//go:embed web/*
var webFS embed.FS

func newHTTPHandler(manager *jobManager) http.Handler {
	webContent, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
			return
		}
		data, err := fs.ReadFile(webContent, "index.html")
		if err != nil {
			http.Error(w, "halaman tidak tersedia", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
	})

	mux.HandleFunc("/styles.css", func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(webContent, "styles.css")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Write(data)
	})
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(webContent, "app.js")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Write(data)
	})

	mux.HandleFunc("/api/jobs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
			return
		}
		handleCreateJob(w, r, manager)
	})

	mux.HandleFunc("/api/jobs/", func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.TrimPrefix(r.URL.Path, "/api/jobs/")
		if trimmed == "" {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(trimmed, "/download") {
			id := strings.TrimSuffix(trimmed, "/download")
			id = strings.TrimSuffix(id, "/")
			if r.Method != http.MethodGet {
				http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
				return
			}
			handleDownload(w, r, manager, id)
			return
		}
		id := trimmed
		if strings.Contains(id, "/") {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method tidak diizinkan", http.StatusMethodNotAllowed)
			return
		}
		handleStatus(w, r, manager, id)
	})

	return mux
}

func handleCreateJob(w http.ResponseWriter, r *http.Request, m *jobManager) {
	// ensure multipart temp files are cleaned up
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	defer func() {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
	}()

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Permintaan tidak valid. Pilih file .xlsx yang valid.")
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
	}()

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "File tidak ditemukan. Pilih workbook .xlsx pada field 'file'.")
		return
	}
	defer file.Close()

	filename := ""
	if header != nil {
		filename = header.Filename
	}
	if filename == "" {
		writeJSONError(w, http.StatusBadRequest, "Nama file tidak boleh kosong. Gunakan file .xlsx.")
		return
	}

	status, err := m.startJob(filename, file)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(status)
}

func handleStatus(w http.ResponseWriter, r *http.Request, m *jobManager, id string) {
	st, ok := m.status(id)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "Job tidak ditemukan atau sudah kedaluwarsa.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(st)
}

func handleDownload(w http.ResponseWriter, r *http.Request, m *jobManager, id string) {
	f, ready, found, err := m.beginDownload(id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Gagal membuka arsip: %v", err))
		return
	}
	if !found {
		writeJSONError(w, http.StatusNotFound, "Job tidak ditemukan atau sudah kedaluwarsa.")
		return
	}
	if !ready {
		writeJSONError(w, http.StatusConflict, "Job belum selesai. Tunggu hingga status complete.")
		return
	}
	defer f.Close()
	succeeded := false
	defer func() {
		m.endDownload(id, succeeded)
	}()

	info, err := f.Stat()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca arsip.")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "SO Labels "+time.Now().Format("2006-01-02 15-04-05")+".zip"))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	if _, err := io.Copy(w, f); err != nil {
		return
	}
	succeeded = true
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
