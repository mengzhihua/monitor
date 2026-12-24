package hostfiles

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBackupCreateListAndRestore(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "note.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := store.Run("backup-create", map[string]string{"path": "docs"})
	if err != nil {
		t.Fatal(err)
	}
	var created Backup
	if err := json.Unmarshal(raw, &created); err != nil || created.ID == "" || created.Path != "docs" {
		t.Fatalf("create: %s %v", raw, err)
	}
	listed, err := store.Run("backup-list", map[string]string{"path": "."})
	if err != nil {
		t.Fatal(err)
	}
	var items []Backup
	if err := json.Unmarshal(listed, &items); err != nil || len(items) != 1 || items[0].ID != created.ID {
		t.Fatalf("list: %s %v", listed, err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "docs")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("backup-restore", map[string]string{"id": created.ID}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "docs", "note.txt"))
	if err != nil || string(got) != "keep" {
		t.Fatalf("restore missing note: %q %v", got, err)
	}
}

func TestBackupRejectsEscapeAndSymlink(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("backup-create", map[string]string{"path": "../docs"}); err == nil {
		t.Fatal("escaped path accepted")
	}
	if runtime.GOOS == "windows" {
		t.Skip("symlink")
	}
	if err := os.Symlink(filepath.Join(dir, "docs"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("backup-create", map[string]string{"path": "link"}); err == nil {
		t.Fatal("symlink backup accepted")
	}
}
