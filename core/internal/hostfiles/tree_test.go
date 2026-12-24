package hostfiles

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepeatedArchiveWithDottedNames(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	const folder = "项目..资料"
	const file = "记录..txt"
	if err := os.Mkdir(filepath.Join(dir, folder), 0750); err != nil {
		t.Fatal(err)
	}
	for i, content := range []string{"初稿", "修订稿"} {
		if err := os.WriteFile(filepath.Join(dir, folder, file), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Run("zip", map[string]string{"path": ".", "names": `["项目..资料"]`, "name": "归档.zip"}); err != nil {
			t.Fatalf("archive %d: %v", i, err)
		}
	}
	for _, version := range []struct{ name, content string }{{"归档", "初稿"}, {"归档 副本", "修订稿"}} {
		if _, err := store.Run("unzip", map[string]string{"path": version.name + ".zip", "dest": "."}); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(dir, version.name, folder, file))
		if err != nil || string(got) != version.content {
			t.Fatalf("%s: got %q, want %q, error %v", version.name, got, version.content, err)
		}
	}
}

func TestCopyMoveZipAndExtract(t *testing.T) {
	dir := t.TempDir()
	store := &Store{Dir: dir}
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "note.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("note.txt", filepath.Join(dir, "docs", "link.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("copy", map[string]string{"path": "docs", "dest": "."}); err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(filepath.Join(dir, "docs 副本", "note.txt"))
	if err != nil || string(copied) != "hello" {
		t.Fatalf("copy: %q %v", copied, err)
	}
	if _, err = os.Stat(filepath.Join(dir, "docs 副本", "link.txt")); !os.IsNotExist(err) {
		t.Fatal("symlink was copied")
	}
	if err = os.Mkdir(filepath.Join(dir, "box"), 0750); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Run("move", map[string]string{"path": "docs/note.txt", "dest": "box"}); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "docs", "note.txt")); !os.IsNotExist(err) {
		t.Fatal("move left the source")
	}
	if _, err = store.Run("move", map[string]string{"path": "docs", "dest": "docs/inner"}); err == nil {
		t.Fatal("moved a directory into itself")
	}
	zipped, err := store.Run("zip", map[string]string{"path": "box", "names": `["note.txt"]`, "name": "notes.zip"})
	if err != nil {
		t.Fatal(err)
	}
	if string(zipped) != `"notes.zip"` {
		t.Fatalf("zip name: %s", zipped)
	}
	if _, err = store.Run("unzip", map[string]string{"path": "box/notes.zip", "dest": "."}); err != nil {
		t.Fatal(err)
	}
	extracted, err := os.ReadFile(filepath.Join(dir, "notes", "note.txt"))
	if err != nil || string(extracted) != "hello" {
		t.Fatalf("unzip: %q %v", extracted, err)
	}
	slip := filepath.Join(dir, "slip.zip")
	file, err := os.Create(slip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(file)
	writer, err := zw.Create("../escape.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.Write([]byte("nope")); err != nil {
		t.Fatal(err)
	}
	if err = zw.Close(); err != nil || file.Close() != nil {
		t.Fatal(err)
	}
	if _, err = store.Run("unzip", map[string]string{"path": "slip.zip", "dest": "."}); err == nil || !strings.Contains(err.Error(), "无效") {
		t.Fatalf("zip slip: %v", err)
	}
}
