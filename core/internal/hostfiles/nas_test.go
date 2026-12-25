package hostfiles

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnzipAcceptsDottedFileName(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.WriteFile(filepath.Join(dir, "a..b.txt"), []byte("dotted"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("zip", map[string]string{"path": ".", "names": `["a..b.txt"]`, "name": "pack.zip"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("unzip", map[string]string{"path": "pack.zip", "dest": "."}); err != nil {
		t.Fatalf("unzip a..b.txt: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "pack", "a..b.txt"))
	if err != nil || string(got) != "dotted" {
		t.Fatalf("extracted %q %v", got, err)
	}
}

func TestMoveIntoSameFolderIsNoop(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("move", map[string]string{"path": "keep.txt", "dest": "."}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "keep.txt"))
	if err != nil || string(got) != "same" {
		t.Fatalf("same-folder move changed the file: %q %v", got, err)
	}
}

func TestTrashRestoreSearchAndUsage(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "report.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "docs", "nested"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "nested", "deep-report.txt"), []byte("nested"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Run("delete", map[string]string{"path": "docs"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "docs")); !os.IsNotExist(err) {
		t.Fatal("deleted folder still listed in place")
	}
	listed, err := store.Run("list", map[string]string{"path": "."})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(listed), trashName) {
		t.Fatalf("trash directory leaked into listing: %s", listed)
	}

	raw, err := store.Run("trash-list", map[string]string{"path": "."})
	if err != nil {
		t.Fatal(err)
	}
	var items []TrashItem
	if err = json.Unmarshal(raw, &items); err != nil || len(items) != 1 || items[0].Original != "docs" {
		t.Fatalf("trash list: %s %v", raw, err)
	}
	if _, err = store.Run("trash-restore", map[string]string{"path": ".", "id": items[0].ID}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "docs", "nested", "deep-report.txt"))
	if err != nil || string(got) != "nested" {
		t.Fatalf("restore: %q %v", got, err)
	}

	found, err := store.Run("search", map[string]string{"path": ".", "query": "report"})
	if err != nil {
		t.Fatal(err)
	}
	var hits []SearchHit
	if err = json.Unmarshal(found, &hits); err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, hit := range hits {
		paths[hit.Path] = true
	}
	if !paths["docs/report.txt"] || !paths["docs/nested/deep-report.txt"] {
		t.Fatalf("search missed nested files: %s", found)
	}

	statRaw, err := store.Run("stat", map[string]string{"path": "docs"})
	if err != nil {
		t.Fatal(err)
	}
	var st Stat
	if err = json.Unmarshal(statRaw, &st); err != nil || st.Kind != "folder" || st.Size != 11 || st.Files < 3 {
		t.Fatalf("stat: %+v %v", st, err)
	}

	usageRaw, err := store.Run("usage", map[string]string{"path": "."})
	if err != nil {
		t.Fatal(err)
	}
	var usage Usage
	if err = json.Unmarshal(usageRaw, &usage); err != nil || usage.Total == 0 || usage.Free > usage.Total {
		t.Fatalf("usage: %+v %v", usage, err)
	}

	if _, err = store.Run("delete", map[string]string{"path": "docs/report.txt"}); err != nil {
		t.Fatal(err)
	}
	raw, err = store.Run("trash-list", map[string]string{"path": "."})
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &items); err != nil || len(items) != 1 {
		t.Fatalf("second trash list: %s %v", raw, err)
	}
	if _, err = store.Run("trash-purge", map[string]string{"path": ".", "id": items[0].ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Run("list", map[string]string{"path": trashName}); err == nil {
		t.Fatal("listed the reserved trash directory")
	}
}

func TestZipAcceptsNestedRelativeNames(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.MkdirAll(filepath.Join(dir, "docs", "nested"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "nested", "deep-report.txt"), []byte("nested"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := store.Run("zip", map[string]string{"path": ".", "names": `["docs/nested/deep-report.txt"]`, "name": "nested.zip"})
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err = json.Unmarshal(raw, &name); err != nil || name != "nested.zip" {
		t.Fatalf("zip name %s %v", raw, err)
	}
}

func TestUsageDoesNotTakeTheFileLock(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	store.mu.Lock()
	defer store.mu.Unlock()
	raw, err := store.Run("usage", map[string]string{"path": "."})
	if err != nil {
		t.Fatal(err)
	}
	var usage Usage
	if err = json.Unmarshal(raw, &usage); err != nil || usage.Total == 0 || usage.Free > usage.Total {
		t.Fatalf("usage while locked: %+v %v", usage, err)
	}
	if _, err = store.Run("list", map[string]string{"path": "."}); err == nil || !strings.Contains(err.Error(), "进行中") {
		t.Fatalf("list should still wait for the file lock: %v", err)
	}
}

func TestZipReturnsArchiveName(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("zip"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := store.Run("zip", map[string]string{"path": ".", "names": `["note.txt"]`, "name": "归档.zip"})
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err = json.Unmarshal(raw, &name); err != nil || name != "归档.zip" {
		t.Fatalf("zip name %s %v", raw, err)
	}
}
