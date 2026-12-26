package tsdb

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func checkIndexSizes(t *testing.T, s *Store) {
	t.Helper()
	for _, info := range s.Tiers() {
		dir := s.tier0()
		if info.Tier > 0 {
			dir = s.tiers[info.Tier-1].dir
		}
		var size int64
		var count int
		err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if filepath.Ext(path) == ".blk" {
				st, err := e.Info()
				if err != nil {
					return err
				}
				size += st.Size()
				count++
			}
			return nil
		})
		if err != nil || count != info.Blocks || size != info.Bytes {
			t.Fatalf("tier %+v files=%d bytes=%d err=%v", info, count, size, err)
		}
	}
}

func TestRetentionBudgetsAcrossSeries(t *testing.T) {
	opt := Options{Dir: t.TempDir(), BlockSize: 2, Tiers: []TierSpec{{Every: 60, BlockSize: 2}}}
	s, err := Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// a and b tie at 120; c is exhausted when selecting the oldest prefix.
	for name, starts := range map[string][]int64{"a": {120, 240, 360}, "b": {120, 300}, "c": {60}} {
		for _, start := range starts {
			s.Append(name, start, 1)
			s.Append(name, start+1, 2)
		}
	}
	checkIndexSizes(t, s)
	a, b := s.series["a"], s.series["b"]
	limit := a.blocks[1].size + a.blocks[2].size + b.blocks[0].size + b.blocks[1].size
	s.opt.RetentionSize = limit
	s.enforceRetention()
	info := s.Tiers()[0]
	if info.Bytes != limit || info.RetentionBytes != limit || info.Blocks != 4 || a.blocks[0].start != 240 || b.blocks[0].start != 120 || len(s.series["c"].blocks) != 0 {
		t.Fatal(info)
	}
	checkIndexSizes(t, s)
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	checkIndexSizes(t, reloaded)
	if reloaded.Tiers()[0].Bytes != limit {
		t.Fatal("removed blocks restored")
	}
	reloaded.opt.RetentionSize = 1
	reloaded.enforceRetention()
	if reloaded.Tiers()[0].Bytes != 0 {
		t.Fatal("budget smaller than one block not enforced")
	}
	reloaded.tiers[0].spec.Retention = time.Second
	reloaded.enforceRetention()
	checkIndexSizes(t, reloaded)
	if reloaded.Tiers()[1].Blocks != 0 {
		t.Fatal("expired tier retained")
	}
}

func TestIdleRetentionDoesNotRewriteCheckpoint(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Retention: time.Hour, Tiers: []TierSpec{{Every: 60, Retention: time.Minute}}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Append("idle", time.Now().Unix(), 1)
	if err = s.Flush(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir(), checkpointFile)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		s.enforceRetention()
		if err = s.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	after, err := os.Stat(path)
	p := s.Persistence()
	if err != nil || !os.SameFile(before, after) || p.Written != 1 || p.Skipped != 3 || p.WALBytes != walHeader || p.LastChecked < p.Finished {
		t.Fatal(p, err)
	}
	// Expiring only a rollup (no new raw samples) must dirty the checkpoint.
	tier := s.tiers[0].get("idle")
	tier.mu.Lock()
	tier.open.TS -= 3600
	tier.mu.Unlock()
	s.enforceRetention()
	if err = s.Flush(); err != nil || s.Persistence().Written != 2 {
		t.Fatal("expiration not persisted", err)
	}
}

func TestRetentionRetriesFailedDeletion(t *testing.T) {
	dir := t.TempDir()
	path := blockFile(dir, 1)
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "busy"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	blocks := []blockMeta{{start: 1, end: 2, size: 5}, {start: 3, end: 4, size: 7}}
	total := int64(12)
	if dropBlocks(dir, &blocks, &total, 1) || len(blocks) != 2 || total != 12 {
		t.Fatal("failed unlink disappeared from the index")
	}
	if _, err := writeBlockFile(path, "id", 1, 2, 2, []byte{1}); err == nil {
		t.Fatal("published over a directory")
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("failed block leaked a temporary file")
	}
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if !dropBlocks(dir, &blocks, &total, 1) || len(blocks) != 1 || blocks[0].start != 3 || total != 7 {
		t.Fatal("retry dropped wrong blocks")
	}
}
