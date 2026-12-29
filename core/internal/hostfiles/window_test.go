package hostfiles

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLargeDirectoryWindows(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	// A directory large enough to exceed the old limit and cross several
	// ReadDir calls, including private entries that must not shift the result.
	const count = listLimit + 8
	for i := count - 1; i >= 0; i-- {
		if err := os.WriteFile(filepath.Join(s.Dir, fmt.Sprintf("%05d.txt", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(s.Dir, trashName), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run("list", nil); err == nil {
		t.Fatal("legacy client silently got a partial list")
	}
	// A conflict check must cover names in every batch without exporting
	// the whole directory or granting a path lookup outside this directory.
	raw, err := s.Run("list", map[string]string{"check_names": `["04003.txt","absent","00000.txt"]`})
	var occupied []Entry
	if err != nil || json.Unmarshal(raw, &occupied) != nil || len(occupied) != 2 || occupied[0].Name != "04003.txt" || occupied[1].Name != "00000.txt" {
		t.Fatalf("conflict check: %v %v", occupied, err)
	}
	for _, input := range []string{`["nested/item"]`, `[".monitor-trash"]`, `[".."]`, `["."]`, `[]`, `bad`} {
		if _, err := s.Run("list", map[string]string{"check_names": input}); err == nil {
			t.Fatalf("accepted invalid check: %s", input)
		}
	}
	read := func(batch, focus string) directoryWindow {
		raw, err := s.Run("list", map[string]string{"window": "1", "batch": batch, "focus": focus})
		if err != nil {
			t.Fatal(err)
		}
		var w directoryWindow
		if err := json.Unmarshal(raw, &w); err != nil {
			t.Fatal(err)
		}
		if w.Count != count || w.Skipped != 0 || w.Partial || w.Batches != 5 {
			t.Fatalf("coverage %d %d %v %d", w.Count, w.Skipped, w.Partial, w.Batches)
		}
		return w
	}
	first := read("", "")
	if first.Batch != 1 || len(first.Items) != windowSize || first.Items[0].Name != "00000.txt" {
		t.Fatal("missing first batch")
	}
	focused := read("1", "04003.txt")
	if focused.Batch != 5 || len(focused.Items) != count-4000 || focused.Items[3].Name != "04003.txt" {
		t.Fatal("focus not located")
	}
	next := read("2", "")
	if next.Batch != 2 || next.Items[0].Name != "01000.txt" {
		t.Fatal("batch overlap")
	}
	for _, focus := range []string{"..", ".MONITOR-TRASH", "dir/item"} {
		if _, err := s.Run("list", map[string]string{"window": "1", "focus": focus}); err == nil {
			t.Fatal("accepted non-child target")
		}
	}
}

func TestSearchAcrossBatchesAndCancellation(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for i := range 180 {
		name := fmt.Sprintf("report-%03d.txt", i)
		if err := os.WriteFile(filepath.Join(s.Dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := map[string]string{"query": "RePoRt"}
	raw, err := s.Run("search", args)
	if err != nil {
		t.Fatal(err)
	}
	var hits []SearchHit
	if err := json.Unmarshal(raw, &hits); err != nil || len(hits) != 180 {
		t.Fatal("search missed a directory batch")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.RunContext(ctx, "search", args); err != context.Canceled {
		t.Fatal("search ignored cancellation", err)
	}
}
