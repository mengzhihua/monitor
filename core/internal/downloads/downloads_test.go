package downloads

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDownloadWritesFileAndRejectsBadURL(t *testing.T) {
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	t.Cleanup(server.Close)
	store := New(dir)
	if _, err := store.Start("file:///etc/passwd", "x"); err == nil {
		t.Fatal("file URL accepted")
	}
	job, err := store.Start(server.URL+"/pkg.bin", "pkg.bin")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, item := range store.List() {
			if item.ID == job.ID && item.State == "done" {
				got, err := os.ReadFile(filepath.Join(dir, "pkg.bin"))
				if err != nil || string(got) != "payload" {
					t.Fatalf("saved %q %v", got, err)
				}
				return
			}
			if item.ID == job.ID && item.State == "failed" {
				t.Fatalf("download failed: %s", item.Error)
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("download did not finish")
}
