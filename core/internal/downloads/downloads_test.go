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

func TestDesktopDownloadProgressPublicationAndCancel(t *testing.T) {
	for _, mode := range []string{"finish", "conflict", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			release := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("signature") != "fixture" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				w.Header().Set("Content-Length", "6")
				_, _ = w.Write([]byte("abc"))
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
				case <-release:
					_, _ = w.Write([]byte("def"))
				}
			}))
			t.Cleanup(server.Close)
			store := New(root)
			t.Cleanup(store.Close)
			dest := "docs/file.txt"
			job, err := store.Start(server.URL+"/file?signature=fixture", dest)
			if err != nil || job.State != "running" || job.URL != server.URL {
				t.Fatalf("start: %+v, %v", job, err)
			}
			target := filepath.Join(root, filepath.FromSlash(dest))
			wait := func(check func(Job) bool) {
				t.Helper()
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					if check(store.List()[0]) {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatalf("unexpected download state: %+v", store.List())
			}
			wait(func(j Job) bool { return j.State == "running" && j.Written == 3 && j.Size == 6 })
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatal("exposed a partial result")
			}
			switch mode {
			case "conflict":
				if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			case "cancel":
				if err := store.Cancel(job.ID); err != nil {
					t.Fatal(err)
				}
			}
			close(release)
			want := map[string]string{"finish": "done", "conflict": "failed", "cancel": "canceled"}[mode]
			wait(func(j Job) bool {
				files, err := os.ReadDir(filepath.Dir(target))
				expected := 1
				if mode == "cancel" {
					expected = 0
				}
				return err == nil && len(files) == expected && j.State == want && j.URL == server.URL
			})
			got, err := os.ReadFile(target)
			if mode == "cancel" {
				if !os.IsNotExist(err) {
					t.Fatalf("canceled job published data: %v", err)
				}
				return
			}
			if err != nil || (mode == "conflict" && string(got) != "original") || (mode == "finish" && string(got) != "abcdef") {
				t.Fatalf("incorrect publication: %q %v", got, err)
			}
		})
	}
}
