package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/xuri/excelize/v2"
)

func createValidWorkbook(path string) error {
	f := excelize.NewFile()
	defer f.Close()
	headers := []string{"entitas", "no_so", "tgl_so", "NAMA OUTLET", "PRODUK", "PACK/CTN", "QTY KIRIM", "QTY CTN"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue("Sheet1", cell, h)
	}
	for i := 0; i < 3; i++ {
		row := []interface{}{"PT", fmt.Sprintf("SO-%d", i), "2026-10-05", "Toko", "Produk", 12, 25, 1}
		for j, v := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+2)
			f.SetCellValue("Sheet1", cell, v)
		}
	}
	return f.SaveAs(path)
}

func TestWebServesEmbeddedPage(t *testing.T) {
	jm := newJobManager(fakeProcessorSuccess, fakeArchiveOK, 1000, 1000)
	h := newHTTPHandler(jm)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status %d want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Generator Label") {
		t.Error("page should contain title")
	}
}

func TestCreateJobRejectsMissingMalformedAndUnsupportedUpload(t *testing.T) {
	jm := newJobManager(fakeProcessorSuccess, fakeArchiveOK, 1000, 1000)
	h := newHTTPHandler(jm)

	// missing file field
	{
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		w.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/jobs", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("missing file: got %d want 400", rec.Code)
		}
		// no workspace leak — jobs should be 0
		jm.mu.Lock()
		n := len(jm.jobs)
		jm.mu.Unlock()
		if n != 0 {
			t.Errorf("expected 0 jobs after missing file, got %d", n)
		}
	}
	// malformed multipart (invalid content type)
	{
		req := httptest.NewRequest(http.MethodPost, "/api/jobs", strings.NewReader("not multipart"))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=bad")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("malformed: got %d want 400", rec.Code)
		}
	}
	// unsupported extension .pdf via handler
	{
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		fw, _ := w.CreateFormFile("file", "doc.pdf")
		fw.Write([]byte("pdf content"))
		w.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/jobs", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("unsupported extension: got %d want 400", rec.Code)
		}
	}
	// wrong field name
	{
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		fw, _ := w.CreateFormFile("wrong", "test.xlsx")
		fw.Write([]byte("xlsx"))
		w.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/jobs", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("wrong field: got %d want 400", rec.Code)
		}
	}
}

func TestCreateJobRejectsInvalidWorkbook(t *testing.T) {
	jm := newJobManager(processWorkbookWithProgress, fakeArchiveOK, 1000, 1000)
	h := newHTTPHandler(jm)

	//bogus .xlsx that is not a valid workbook (plain text)
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", "bad.xlsx")
	fw.Write([]byte("not a valid excel"))
	w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/jobs", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload bad xlsx: got %d want 201 (async processing)", rec.Code)
	}
	// poll until failed
	var jobID string
	{
		body := rec.Body.Bytes()
		// parse json to get id
		import_json := func(b []byte) string {
			// minimal parse
			s := string(b)
			idx := strings.Index(s, "\"id\"")
			if idx == -1 {
				return ""
			}
			sub := s[idx:]
			_ = strings.Index(sub, "\"")
			// use simple extraction
			start := strings.Index(sub, ":\"")
			if start == -1 {
				return ""
			}
			sub = sub[start+2:]
			end := strings.Index(sub, "\"")
			if end == -1 {
				return ""
			}
			return sub[:end]
		}
		jobID = import_json(body)
	}
	if jobID == "" {
		t.Fatal("job id not found in response")
	}
	// wait for failed phase
	waitForPhase(t, jm, jobID, "failed", 5*time.Second)
}

func TestJobStatusAndDownloadRequireReadyJob(t *testing.T) {
	jm := newJobManager(fakeProcessorSuccess, fakeArchiveOK, 1000, 1000)
	h := newHTTPHandler(jm)

	// unknown job -> 404
	req := httptest.NewRequest(http.MethodGet, "/api/jobs/unknown-id", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown job: got %d want 404", rec.Code)
	}
	// early download before complete -> 409, and unknown download -> 404
	// create a slow job
	slowJM := newJobManager(func(inputPath, outputDir string, ocs, pcp int, onProgress func(progressUpdate)) (int, int, error) {
		time.Sleep(500 * time.Millisecond)
		os.MkdirAll(outputDir, 0755)
		os.WriteFile(filepath.Join(outputDir, "labels-test-000001.pdf"), []byte("%PDF-1.4"), 0644)
		return 1, 1, nil
	}, fakeArchiveOK, 1000, 1000)
	slowH := newHTTPHandler(slowJM)
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", "test.xlsx")
	fw.Write([]byte("x"))
	w.Close()
	req2 := httptest.NewRequest(http.MethodPost, "/api/jobs", &buf)
	req2.Header.Set("Content-Type", w.FormDataContentType())
	rec2 := httptest.NewRecorder()
	slowH.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("create slow job: %d", rec2.Code)
	}
	// extract id quickly
	body2 := rec2.Body.String()
	extractID := func(s string) string {
		idx := strings.Index(s, "\"id\"")
		if idx == -1 {
			return ""
		}
		sub := s[idx:]
		start := strings.Index(sub, ":\"")
		if start == -1 {
			return ""
		}
		sub = sub[start+2:]
		end := strings.Index(sub, "\"")
		if end == -1 {
			return ""
		}
		return sub[:end]
	}
	slowID := extractID(body2)
	// immediate download attempt -> 409
	req3 := httptest.NewRequest(http.MethodGet, "/api/jobs/"+slowID+"/download", nil)
	rec3 := httptest.NewRecorder()
	slowH.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusConflict {
		t.Errorf("early download: got %d want 409", rec3.Code)
	}
	// unknown download
	req4 := httptest.NewRequest(http.MethodGet, "/api/jobs/unknown-id/download", nil)
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusNotFound {
		t.Errorf("unknown download: got %d want 404", rec4.Code)
	}
}

func TestUploadReportsLiveProgressAndDownloadsPDFChunksAsZIP(t *testing.T) {
	jm := newJobManager(processWorkbookWithProgress, createZIPArchive, 1000, 1000)
	h := newHTTPHandler(jm)
	srv := httptest.NewServer(h)
	defer srv.Close()

	// create valid workbook
	tmpDir := t.TempDir()
	wbPath := filepath.Join(tmpDir, "valid.xlsx")
	if err := createValidWorkbook(wbPath); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(wbPath)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", "valid.xlsx")
	fw.Write(data)
	w.Close()

	resp, err := http.Post(srv.URL+"/api/jobs", w.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /api/jobs %d: %s", resp.StatusCode, string(b))
	}
	body, _ := io.ReadAll(resp.Body)
	extractID := func(s string) string {
		idx := strings.Index(s, "\"id\"")
		if idx == -1 {
			return ""
		}
		sub := s[idx:]
		start := strings.Index(sub, ":\"")
		if start == -1 {
			return ""
		}
		sub = sub[start+2:]
		end := strings.Index(sub, "\"")
		if end == -1 {
			return ""
		}
		return sub[:end]
	}
	id := extractID(string(body))
	if id == "" {
		t.Fatal("no job id")
	}

	// poll until complete with bounded timeout
	deadline := time.Now().Add(10 * time.Second)
	var lastStatus string
	for time.Now().Before(deadline) {
		r, err := http.Get(srv.URL + "/api/jobs/" + id)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		lastStatus = string(b)
		if strings.Contains(lastStatus, "\"phase\":\"complete\"") {
			break
		}
		if strings.Contains(lastStatus, "\"phase\":\"failed\"") {
			t.Fatalf("job failed: %s", lastStatus)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !strings.Contains(lastStatus, "\"phase\":\"complete\"") {
		t.Fatalf("timeout waiting for complete, last: %s", lastStatus)
	}
	// download ZIP
	resp2, err := http.Get(srv.URL + "/api/jobs/" + id + "/download")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp2.Body)
		t.Fatalf("download %d: %s", resp2.StatusCode, string(b))
	}
	if ct := resp2.Header.Get("Content-Type"); !strings.Contains(ct, "zip") {
		t.Errorf("content-type %q want zip", ct)
	}
	zipData, _ := io.ReadAll(resp2.Body)
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		t.Fatalf("zip reader: %v", err)
	}
	if len(zr.File) == 0 {
		t.Fatal("ZIP empty")
	}
	for _, zf := range zr.File {
		base := zf.Name
		if i := strings.LastIndex(base, "/"); i >= 0 {
			base = base[i+1:]
		}
		if !strings.HasPrefix(base, "labels-") {
			t.Errorf("ZIP entry %q should start with labels-", zf.Name)
		}
		if !strings.HasSuffix(strings.ToLower(zf.Name), ".pdf") {
			t.Errorf("ZIP entry %q not pdf", zf.Name)
			continue
		}
		rc, _ := zf.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		// extract to temp file for pdfcpu
		tf := filepath.Join(t.TempDir(), strings.ReplaceAll(zf.Name, "/", "_"))
		os.WriteFile(tf, data, 0644)
		pages, err := api.PageCountFile(tf)
		if err != nil {
			t.Fatalf("pdfcpu page count %q: %v", zf.Name, err)
		}
		if pages < 1 {
			t.Errorf("pdf %q pages %d want >=1", zf.Name, pages)
		}
	}
}
