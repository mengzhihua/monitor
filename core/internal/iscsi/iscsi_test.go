package iscsi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Targets == nil {
		t.Fatal("nil targets")
	}
}

func TestListLUNsReadsAllPortalGroups(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{
		filepath.Join(root, "tpgt_1", "lun", "lun_0"),
		filepath.Join(root, "tpgt_2", "lun", "lun_1"),
	} {
		if err := os.MkdirAll(path, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	luns := listLUNs(root)
	if len(luns) != 2 {
		t.Fatalf("luns: %v", luns)
	}
}
