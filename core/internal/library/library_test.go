package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanPhotosAndOpenRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "album"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "album", "a.jpg"), []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "song.mp3"), []byte("id3"), 0o600); err != nil {
		t.Fatal(err)
	}
	photos, err := Scan(dir, "photo")
	if err != nil || len(photos) != 1 || photos[0].Path != "album/a.jpg" {
		t.Fatalf("photos: %+v %v", photos, err)
	}
	media, err := Scan(dir, "media")
	if err != nil || len(media) != 1 || media[0].Kind != "audio" {
		t.Fatalf("media: %+v %v", media, err)
	}
	if _, _, _, err := Open(dir, "../album/a.jpg"); err == nil {
		t.Fatal("traversal accepted")
	}
	file, info, ctype, err := Open(dir, "album/a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if info.Size() != 4 || ctype == "" {
		t.Fatalf("open: size=%d type=%s", info.Size(), ctype)
	}
}
