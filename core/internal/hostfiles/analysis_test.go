package hostfiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func readAnalysis(t *testing.T, s *Store, args map[string]string) FileReport {
	t.Helper()
	raw, err := s.Run("analyze", args)
	if err != nil {
		t.Fatal(err)
	}
	var result FileReport
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), ".monitor-") || strings.Contains(string(raw), "CONFIDENTIAL") {
		t.Fatal("private file or content in report")
	}
	return result
}

func TestAnalysisScopeAndFilters(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	stamp := time.Unix(1700000000, 0)
	for rel, size := range map[string]int{"root.txt": 20, "Photos/A/Pic.JPG": 30, "Photos/A/empty.jpg": 0, "Photos/B/new.mp4": 40, "Photos/song.flac": 8, "book.tar.gz": 10,
		trashName + "/private": 400, backupName + "/secret": 500, versionName + "/history": 1, "Photos/" + stagePrefix + "tmp": 120} {
		name := filepath.Join(s.Dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(strings.Repeat("CONFIDENTIAL", size)[:size]), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	r := readAnalysis(t, s, nil)
	if r.At == 0 || r.Limit != "" || r.Total != (fileTotals{6, 108}) || r.Direct != (fileTotals{2, 30}) || len(r.Files) != 6 || r.FolderCount != 1 || len(r.Folders) != 1 || r.Folders[0] != (folderTotal{"Photos", fileTotals{4, 78}}) || r.Kinds["archive"].Size != 10 || r.Kinds["image"] != (fileTotals{2, 30}) {
		t.Fatalf("bad totals: %+v", r)
	}
	args := map[string]string{"path": "Photos", "kind": "image", "query": "piC", "extension": ".jpg", "min_size": "30", "max_size": "30", "since": "1700000000", "until": "1700000001"}
	held := readAnalysis(t, s, map[string]string{"retained": "1"})
	if held.Retained == nil || *held.Retained != (retainedBytes{Trash: 400, Versions: 1, Backups: 500}) || held.Total != r.Total || len(held.Files) != len(r.Files) || r.Retained != nil {
		t.Fatalf("retained data changed visible totals or exposed files: %+v", held)
	}
	if held.Volume != nil && (held.Volume.Total == 0 || held.Volume.Free > held.Volume.Total) {
		t.Fatal("invalid volume totals")
	}
	args["retained"] = "1"
	r = readAnalysis(t, s, args)
	if r.Retained != nil || r.Total != (fileTotals{1, 30}) || len(r.Files) != 1 || r.Files[0].Path != "Photos/A/Pic.JPG" || len(r.Folders) != 1 || r.Folders[0].Name != "A" {
		t.Fatalf("bad match: %+v", r)
	}
	args["since"] = "1699999999"
	args["until"] = "1700000000"
	if r := readAnalysis(t, s, args); r.Total.Count != 0 || r.Files == nil || r.Folders == nil || r.Kinds == nil {
		t.Fatal("end of date range must be exclusive")
	}
	for _, bad := range []map[string]string{{"path": ".."}, {"path": "/etc"}, {"path": "Photos/../Photos"}, {"path": trashName}, {"path": ".MONITOR-VERSIONS"}, {"path": "root.txt"}, {"kind": "bogus"}, {"min_size": "-3"}, {"max_size": "2", "min_size": "3"}, {"until": "1", "since": "1"}, {"query": strings.Repeat("a", 256)}, {"extension": "a/b"}} {
		if _, err := s.Run("analyze", bad); err == nil {
			t.Errorf("accepted invalid filter: %v", bad)
		}
	}
}

func TestAnalysisNoLinksOrWrites(t *testing.T) {
	root := filepath.Join(t.TempDir(), "uncreated")
	s := &Store{Dir: root, Create: true}
	if r := readAnalysis(t, s, nil); r.Total.Count != 0 {
		t.Fatal("unexpected files")
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("read-only report created a directory")
	}
	if err := os.MkdirAll(filepath.Join(root, trashName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(trashName, filepath.Join(root, "alias")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if r := readAnalysis(t, s, nil); r.Skipped != 2 || r.Total.Count != 0 {
		t.Fatalf("unexpected traversal: %+v", r)
	}
	for _, name := range []string{"alias", "alias/inner", "escape"} {
		if _, err := s.Run("analyze", map[string]string{"path": name}); err == nil {
			t.Fatal("followed link")
		}
	}
}

func TestAnalysisBoundedAndCancelled(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for i := range 155 {
		p := filepath.Join(s.Dir, fmt.Sprintf("%03d.dat", i))
		if err := os.WriteFile(p, make([]byte, i), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(1700000000+int64(i), 0)
		if err := os.Chtimes(p, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	r := readAnalysis(t, s, nil)
	if r.Total.Count != 155 || r.Top != analysisTop || len(r.Files) != 2*analysisTop || r.Files[0].Size != 154 || !slices.ContainsFunc(r.Files, func(f fileSample) bool { return f.Size == 0 }) {
		t.Fatalf("bad ranking after multiple batches %+v", r)
	}
	filter, _ := parseAnalysisFilter(nil)
	scan := newAnalysis(filter)
	scan.budget = 7
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = scan.walk(t.Context(), root, ".", 0, nil); err != nil || scan.Limit != "entries" || scan.Visited != 7 || scan.Total.Count != 7 {
		t.Fatal("missing partial report")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = s.RunContext(ctx, "analyze", nil); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
	if s.stopAnalysis != nil {
		t.Fatal("did not release analysis slot")
	}
	ctx, stop := context.WithCancel(t.Context())
	s.stopAnalysis = stop
	if _, err = s.Run("analyze", nil); err == nil {
		t.Fatal("concurrent report accepted")
	}
	if _, err = s.Run("list", nil); err != nil {
		t.Fatal("analysis blocked listing", err)
	}
	s.Close()
	if ctx.Err() == nil {
		t.Fatal("running analysis not cancelled on close")
	}
	if _, err = s.Run("analyze", nil); err == nil {
		t.Fatal("closed store accepted analysis")
	}
}

func TestRetentionReflectsFileLifecycle(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	t.Cleanup(s.Close)
	run := func(action string, args map[string]string) json.RawMessage {
		t.Helper()
		out, err := s.Run(action, args)
		if err != nil {
			t.Fatal(action, err)
		}
		return out
	}
	run("mkdir", map[string]string{"path": "archive"})
	run("upload", map[string]string{"path": "archive/private-name.txt", "data": "Zmlyc3Q="})
	run("upload", map[string]string{"path": "archive/private-name.txt", "data": "c2Vjb25k", "overwrite": "1"})
	run("backup-create", map[string]string{"path": "archive"})
	run("delete", map[string]string{"path": "archive/private-name.txt"})
	size := func(base string) int64 {
		var total int64
		err := filepath.Walk(filepath.Join(s.Dir, base), func(_ string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.Mode().IsRegular() {
				total += info.Size()
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	want := retainedBytes{Trash: size(trashName), Backups: size(backupName), Versions: size(versionName)}
	if want.Trash <= 6 || want.Versions <= 5 || want.Backups == 0 {
		t.Fatal("missing fixture data")
	}
	raw := run("analyze", map[string]string{"retained": "1"})
	var r FileReport
	if err := json.Unmarshal(raw, &r); err != nil || r.Retained == nil || *r.Retained != want || r.Total.Count != 0 || len(r.Files) != 0 || strings.Contains(string(raw), "private-name") || r.Limit != "" || r.Skipped != 0 {
		t.Fatalf("expected private data by bytes only: %s", raw)
	}
	var bin []TrashItem
	if err := json.Unmarshal(run("trash-list", nil), &bin); err != nil || len(bin) != 1 {
		t.Fatal("missing recycled file")
	}
	run("trash-restore", map[string]string{"id": bin[0].ID})
	back := readAnalysis(t, s, map[string]string{"retained": "1"})
	want.Trash = 0
	if back.Total != (fileTotals{1, 6}) || back.Retained == nil || *back.Retained != want {
		t.Fatal("restoring file should leave backups and versions intact")
	}
}

func TestRetainedUsageRespectsLimitsAndDoesNotFollowLinks(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	if err := os.Mkdir(filepath.Join(s.Dir, trashName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, trashName, "item"), []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	scan := newAnalysis(analysisFilter{})
	scan.budget = 0
	scan.retainedUsage(t.Context(), root)
	if scan.Limit != "entries" || scan.Retained != nil {
		t.Fatal("limited retention shown as zero")
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(s.Dir, backupName)); err != nil {
		t.Skip(err)
	}
	r := readAnalysis(t, s, map[string]string{"retained": "1"})
	if r.Retained != nil || r.Skipped == 0 {
		t.Fatal("unsafe retained root presented as complete")
	}
}
