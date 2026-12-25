package hostfiles

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestChmodAndRejectInvalidMode(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("chmod", map[string]string{"path": "note.txt", "mode": "0644"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "note.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
		t.Fatalf("mode=%v", info.Mode().Perm())
	}
	if _, err := store.Run("chmod", map[string]string{"path": "note.txt", "mode": "1777"}); err == nil {
		t.Fatal("setuid-style mode accepted")
	}
	if _, err := store.Run("chmod", map[string]string{"path": "../note.txt", "mode": "0644"}); err == nil {
		t.Fatal("escaped chmod accepted")
	}
}

func TestOverwriteKeepsAndRestoresVersion(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if _, err := store.Run("upload", map[string]string{"path": "note.txt", "data": "b2xk"}); err != nil { // "old"
		t.Fatal(err)
	}
	if _, err := store.Run("upload", map[string]string{"path": "note.txt", "data": "bmV3", "overwrite": "1"}); err != nil { // "new"
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "note.txt"))
	if err != nil || string(got) != "new" {
		t.Fatalf("overwrite wrote %q %v", got, err)
	}
	raw, err := store.Run("versions-list", map[string]string{"path": "note.txt"})
	if err != nil {
		t.Fatal(err)
	}
	var items []FileVersion
	if err := json.Unmarshal(raw, &items); err != nil || len(items) != 1 || items[0].Path != "note.txt" {
		t.Fatalf("versions: %s %v", raw, err)
	}
	if _, err := store.Run("versions-restore", map[string]string{"id": items[0].ID}); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(filepath.Join(dir, "note.txt"))
	if err != nil || string(got) != "old" {
		t.Fatalf("restore wrote %q %v", got, err)
	}
}
