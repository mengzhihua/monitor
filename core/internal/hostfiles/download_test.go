//go:build unix || windows

package hostfiles

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestDownloadDetectsReplacedFile(t *testing.T) {
	store := &Store{Dir: t.TempDir()}
	const name = "report.bin"
	target := filepath.Join(store.Dir, name)
	stamp := time.Unix(1700000000, 0)
	write := func(path string, value byte) {
		t.Helper()
		if err := os.WriteFile(path, bytes.Repeat([]byte{value}, MaxBytes+1), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	write(target, 'a')
	start, err := store.Run("read-chunk", map[string]string{"path": name, "offset": "0"})
	if err != nil {
		t.Fatal(err)
	}
	var first struct{ Revision string }
	if err := json.Unmarshal(start, &first); err != nil || first.Revision == "" {
		t.Fatalf("invalid first chunk revision: %v", err)
	}
	replacement := filepath.Join(store.Dir, "replacement")
	write(replacement, 'b')
	if err := os.Rename(replacement, target); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Run("read-chunk", map[string]string{"path": name, "offset": strconv.Itoa(MaxBytes), "revision": first.Revision}); err == nil {
		t.Fatal("accepted a chunk from a different file with the same size and modification time")
	}
}
