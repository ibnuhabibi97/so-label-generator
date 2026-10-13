package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type archiveCreator func(outputDirectory string, archivePath string) error

type jobStatus struct {
	ID               string `json:"id"`
	Phase            string `json:"phase"`
	Message          string `json:"message"`
	BatchesCompleted int    `json:"batchesCompleted"`
	OrdersProcessed  int    `json:"ordersProcessed"`
	ChunksCompleted  int    `json:"chunksCompleted"`
	LastChunkPages   int    `json:"lastChunkPages"`
	Error            string `json:"error"`
}

type job struct {
	status      jobStatus
	workspace   string
	outputDir   string
	archivePath string
	terminalAt  time.Time
	downloading bool
}

type jobManager struct {
	mu             sync.Mutex
	jobs           map[string]*job
	processor      workbookProcessor
	createArchive  archiveCreator
	orderChunkSize int
	pdfChunkPages  int
}

func newJobManager(process workbookProcessor, createArchive archiveCreator, orderChunkSize, pdfChunkPages int) *jobManager {
	if createArchive == nil {
		createArchive = createZIPArchive
	}
	return &jobManager{
		jobs:           make(map[string]*job),
		processor:      process,
		createArchive:  createArchive,
		orderChunkSize: orderChunkSize,
		pdfChunkPages:  pdfChunkPages,
	}
}

func (m *jobManager) startJob(filename string, upload io.Reader) (jobStatus, error) {
	if !strings.HasSuffix(strings.ToLower(filename), ".xlsx") {
		return jobStatus{}, fmt.Errorf("file harus berekstensi .xlsx")
	}
	id := uuid.NewString()
	workspace, err := os.MkdirTemp("", "so-label-job-*")
	if err != nil {
		return jobStatus{}, fmt.Errorf("gagal membuat workspace: %w", err)
	}
	outputDir := filepath.Join(workspace, "output")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		os.RemoveAll(workspace)
		return jobStatus{}, err
	}
	inputPath := filepath.Join(workspace, "input.xlsx")
	f, err := os.Create(inputPath)
	if err != nil {
		os.RemoveAll(workspace)
		return jobStatus{}, err
	}
	if _, err := io.Copy(f, upload); err != nil {
		f.Close()
		os.RemoveAll(workspace)
		return jobStatus{}, fmt.Errorf("gagal menyimpan upload: %w", err)
	}
	f.Close()

	archivePath := filepath.Join(workspace, "SO Labels "+time.Now().Format("2006-01-02 15-04-05")+".zip")
	j := &job{
		status: jobStatus{
			ID:      id,
			Phase:   "processing",
			Message: "Memproses workbook...",
		},
		workspace:   workspace,
		outputDir:   outputDir,
		archivePath: archivePath,
	}
	m.mu.Lock()
	m.jobs[id] = j
	snap := j.status
	m.mu.Unlock()

	go m.runJob(id, inputPath, outputDir, archivePath)

	return snap, nil
}

func (m *jobManager) runJob(id, inputPath, outputDir, archivePath string) {
	// progress callback updates job snapshot
	onProgress := func(p progressUpdate) {
		m.mu.Lock()
		defer m.mu.Unlock()
		j, ok := m.jobs[id]
		if !ok {
			return
		}
		if p.Phase != "" {
			j.status.Phase = p.Phase
		}
		if p.Message != "" {
			j.status.Message = p.Message
		}
		j.status.BatchesCompleted = p.BatchesCompleted
		j.status.OrdersProcessed = p.OrdersProcessed
		j.status.ChunksCompleted = p.ChunksCompleted
		j.status.LastChunkPages = p.LastChunkPages
	}

	orders, chunks, err := m.processor(inputPath, outputDir, m.orderChunkSize, m.pdfChunkPages, onProgress)
	if err != nil {
		m.mu.Lock()
		if j, ok := m.jobs[id]; ok {
			j.status.Phase = "failed"
			j.status.Error = err.Error()
			j.status.Message = "Gagal memproses workbook"
			j.terminalAt = time.Now()
		}
		m.mu.Unlock()
		return
	}

	// packaging phase
	m.mu.Lock()
	if j, ok := m.jobs[id]; ok {
		j.status.Phase = "packaging"
		j.status.Message = "Membuat ZIP..."
		j.status.OrdersProcessed = orders
		j.status.ChunksCompleted = chunks
	}
	m.mu.Unlock()

	if err := m.createArchive(outputDir, archivePath); err != nil {
		m.mu.Lock()
		if j, ok := m.jobs[id]; ok {
			j.status.Phase = "failed"
			j.status.Error = err.Error()
			j.status.Message = "Gagal membuat ZIP"
			j.terminalAt = time.Now()
		}
		m.mu.Unlock()
		return
	}

	m.mu.Lock()
	if j, ok := m.jobs[id]; ok {
		j.status.Phase = "complete"
		j.status.Message = "Selesai"
		j.status.OrdersProcessed = orders
		j.status.ChunksCompleted = chunks
		j.terminalAt = time.Now()
	}
	m.mu.Unlock()
}

func (m *jobManager) status(id string) (jobStatus, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return jobStatus{}, false
	}
	return j.status, true
}

func (m *jobManager) beginDownload(id string) (file *os.File, ready bool, found bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return nil, false, false, nil
	}
	if j.status.Phase != "complete" {
		return nil, false, true, nil
	}
	if j.downloading {
		// already leased — treat as ready but don't double-open
		// open again for new caller
	}
	f, err := os.Open(j.archivePath)
	if err != nil {
		return nil, false, true, err
	}
	j.downloading = true
	return f, true, true, nil
}

func (m *jobManager) endDownload(id string, succeeded bool) {
	m.mu.Lock()
	j, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	j.downloading = false
	if succeeded {
		ws := j.workspace
		delete(m.jobs, id)
		m.mu.Unlock()
		os.RemoveAll(ws)
		return
	}
	m.mu.Unlock()
}

func (m *jobManager) cleanupExpired(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, j := range m.jobs {
		if j.terminalAt.IsZero() {
			continue
		}
		if j.downloading {
			continue
		}
		if now.Sub(j.terminalAt) >= 30*time.Minute {
			ws := j.workspace
			delete(m.jobs, id)
			// remove outside lock? do async remove but safe to do here
			// unlock briefly to avoid blocking? Just remove.
			go os.RemoveAll(ws)
		}
	}
}

func createZIPArchive(outputDirectory, archivePath string) error {
	out, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer out.Close()
	zw := zip.NewWriter(out)

	found := false
	err = filepath.WalkDir(outputDirectory, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".pdf") {
			return nil
		}

		relPath, err := filepath.Rel(outputDirectory, path)
		if err != nil {
			return err
		}

		found = true
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read PDF %q: %w", relPath, err)
		}
		if len(data) == 0 {
			return fmt.Errorf("PDF %q kosong", relPath)
		}
		if !bytesHasPrefix(data, []byte("%PDF")) {
			return fmt.Errorf("PDF %q tidak valid", relPath)
		}

		w, err := zw.Create(relPath)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("tidak ada PDF untuk diarsipkan")
	}
	return zw.Close()
}

func bytesHasPrefix(b, prefix []byte) bool {
	if len(b) < len(prefix) {
		return false
	}
	for i := range prefix {
		if b[i] != prefix[i] {
			return false
		}
	}
	return true
}
