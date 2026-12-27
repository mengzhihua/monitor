package hostfiles

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDuplicateContent(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for name, body := range map[string]string{
		"a.pdf": "CONFIDENTIAL", "docs/b.bin": "CONFIDENTIAL", "docs/c.pdf": "CONFIDENTIAL",
		"other.pdf": "CONFIDENTIAX", "empty": "", "empty2": "", "one": "single",
		trashName + "/hidden": "CONFIDENTIAL", "docs/" + stagePrefix + "staged": "CONFIDENTIAL",
	} {
		file := filepath.Join(s.Dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if r := readAnalysis(t, s, nil); r.Duplicates != nil {
		t.Fatal("content checks enabled by default")
	}
	if _, err := s.Run("analyze", map[string]string{"duplicates": "yes"}); err == nil {
		t.Fatal("accepted invalid flag")
	}
	args := map[string]string{"duplicates": "1", "retained": "1"}
	r := readAnalysis(t, s, args)
	d := r.Duplicates
	if d == nil || d.Checked != 4 || d.Count != 1 || d.Extra != 24 || len(d.Groups) != 1 || d.Groups[0].Count != 3 || d.Groups[0].Files[1].Path != "docs/b.bin" || r.Retained.Trash != 12 {
		t.Fatalf("unexpected result: %+v", r.Duplicates)
	}
	args["extension"] = "pdf"
	if d = readAnalysis(t, s, args).Duplicates; d.Checked != 3 || d.Extra != 12 {
		t.Fatal(d)
	}
	args["path"] = "docs"
	if d = readAnalysis(t, s, args).Duplicates; d.Checked != 0 || d.Count != 0 {
		t.Fatal(d)
	}
}

func TestDuplicateLimitsAndLinks(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	write := func(name, body string) string {
		p := filepath.Join(s.Dir, name)
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := write("first", "aa")
	links := 0
	if os.Link(a, filepath.Join(s.Dir, "alias")) == nil {
		links++
	}
	os.Symlink(a, filepath.Join(s.Dir, "symbolic"))
	args := map[string]string{"duplicates": "1"}
	if d := readAnalysis(t, s, args).Duplicates; d.Links != links || d.Count != 0 {
		t.Fatal(d)
	}
	for i := 0; i < analysisTop+1; i++ {
		for j := 0; j < duplicateExamples+1; j++ {
			write(fmt.Sprintf("%02d-%02d", i, j), strings.Repeat("x", 3+i))
		}
	}
	d := readAnalysis(t, s, args).Duplicates
	if d.Count != analysisTop+1 || len(d.Groups) != analysisTop || len(d.Groups[0].Files) != duplicateExamples || d.Groups[0].Extra != int64(analysisTop+3)*duplicateExamples {
		t.Fatal(d)
	}
}

func TestDuplicateChangedAndBudget(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var files []duplicateCandidate
	for _, name := range []string{"a", "b", "c"} {
		if err := root.WriteFile(name, []byte("same"), 0600); err != nil {
			t.Fatal(err)
		}
		info, err := root.Lstat(name)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, duplicateCandidate{fileSample{Path: name, Size: 4}, info})
	}
	if err := root.Rename("b", "moved"); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("b", []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	d := new(DuplicateReport)
	huge := duplicateCandidate{fileSample: fileSample{Size: duplicateReadBudget}}
	d.verify(t.Context(), root, append([]duplicateCandidate{huge, huge}, files...))
	if d.Checked != 2 || d.Unreadable != 1 || d.OverBudget != 2 || d.Count != 1 || d.Extra != 4 {
		t.Fatalf("%+v", d)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	d = new(DuplicateReport)
	d.verify(ctx, root, files)
	if d.TimedOut != 3 || d.Checked != 0 {
		t.Fatal(d)
	}
}
