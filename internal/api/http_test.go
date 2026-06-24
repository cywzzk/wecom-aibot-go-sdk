package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type nopLogger struct{}

func (nopLogger) Debug(string, ...any) {}
func (nopLogger) Info(string, ...any)  {}
func (nopLogger) Warn(string, ...any)  {}
func (nopLogger) Error(string, ...any) {}

func TestDownloadFileRaw(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="report.pdf"`)
		_, _ = w.Write([]byte("file-content"))
	}))
	defer srv.Close()

	c := NewClient(nopLogger{}, 5*time.Second)
	data, filename, err := c.DownloadFileRaw(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("download error: %v", err)
	}
	if string(data) != "file-content" {
		t.Errorf("got body %q", data)
	}
	if filename != "report.pdf" {
		t.Errorf("got filename %q, want report.pdf", filename)
	}
}

func TestDownloadFileHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()

	c := NewClient(nopLogger{}, 5*time.Second)
	if _, _, err := c.DownloadFileRaw(context.Background(), srv.URL); err == nil {
		t.Error("expected error for 404 status")
	}
}

func TestParseFilename(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   string
	}{
		{"rfc5987", "attachment; filename*=UTF-8''%E6%96%87%E4%BB%B6.txt", "文件.txt"},
		{"quoted", `attachment; filename="test.txt"`, "test.txt"},
		{"unquoted", "attachment; filename=test.txt", "test.txt"},
		{"rfc5987-priority", `attachment; filename="fallback.txt"; filename*=UTF-8''real.txt`, "real.txt"},
		{"empty", "", ""},
		{"none", "attachment", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseFilename(tc.header); got != tc.want {
				t.Errorf("parseFilename(%q) = %q, want %q", tc.header, got, tc.want)
			}
		})
	}
}
