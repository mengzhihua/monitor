package tsdb

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A slow series later in a batch must not let a newer sample get ahead
// of the first one in the WAL. Replay ignores non-increasing timestamps.
func TestWALOrderDuringPartialBatch(t *testing.T) {
	opt := Options{Dir: t.TempDir(), Tiers: []TierSpec{}}
	s, err := Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	slow := s.getOrCreate("slow")
	slow.mu.Lock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.AppendMany(10, []string{"cpu", "slow"}, []float64{1, 2})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, last, ok := s.Bounds("cpu"); ok && last == 10 {
			break
		}
		if time.Now().After(deadline) {
			slow.mu.Unlock()
			<-done
			s.Close()
			t.Fatal("first sample did not arrive")
		}
		time.Sleep(time.Millisecond)
	}
	s.Append("cpu", 11, 3)
	slow.mu.Unlock()
	<-done
	stopWithoutCheckpoint(s)
	s, err = Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	points, err := s.Query("cpu", 10, 11)
	if err != nil || len(points) != 2 || points[0].Value != 1 || points[1].Value != 3 {
		t.Fatalf("replayed %v, err=%v", points, err)
	}
}

func TestWALCrashRecovery(t *testing.T) {
	if dir := os.Getenv("MONITOR_WAL_DIR"); dir != "" {
		s, err := Open(Options{Dir: dir})
		if err != nil {
			os.Exit(2)
		}
		ts, _ := strconv.ParseInt(os.Getenv("MONITOR_WAL_TS"), 10, 64)
		s.Append("wal", ts, 7)
		if err := s.Flush(); err != nil {
			os.Exit(3)
		}
		s.Append("wal", ts+1, 8)
		if s.wal == nil || s.wal.sync() != nil {
			os.Exit(4)
		}
		os.Exit(0)
	}
	dir := t.TempDir()
	ts := int64(1_700_000_000)
	cmd := exec.Command(os.Args[0], "-test.run=^TestWALCrashRecovery$")
	cmd.Env = append(os.Environ(),
		"MONITOR_WAL_DIR="+dir,
		"MONITOR_WAL_TS="+strconv.FormatInt(ts, 10),
	)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v %s", err, b)
	}
	s, err := Open(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pts, err := s.Query("wal", ts, ts+1)
	if err != nil || len(pts) != 2 || pts[0].Value != 7 || pts[1].Value != 8 {
		t.Fatalf("replay %v %v", pts, err)
	}
}

// A torn tail used to stay in the file. The next run appended after it, and the
// run after that stopped at the tear, so every sample taken since the tear was
// never replayed.
func TestTornWALTailDoesNotHideLaterSamples(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	ts := int64(1_700_000_000)
	s.Append("wal", ts, 1)
	if s.wal == nil || s.wal.sync() != nil {
		t.Fatal("sync")
	}
	stopWithoutCheckpoint(s)

	f, err := os.OpenFile(filepath.Join(dir, walFile), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write([]byte{0x04, 0x00, 'x'}); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	s.Append("wal", ts+1, 2)
	if s.wal == nil || s.wal.sync() != nil {
		t.Fatal("sync")
	}
	stopWithoutCheckpoint(s)

	s, err = Open(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pts, err := s.Query("wal", ts, ts+1)
	if err != nil || len(pts) != 2 || pts[0].Value != 1 || pts[1].Value != 2 {
		t.Fatalf("post-tear sample lost: %v %v", pts, err)
	}
}

func TestWALRetainsConcurrentTailAcrossReplacementAndFailure(t *testing.T) {
	opt := Options{Dir: t.TempDir(), BlockSize: 8192, Tiers: []TierSpec{}}
	s, err := Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("x", walMaxIDLen)
	s.Append(id, 1, 1)
	off, err := s.walSyncSize()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.writeCheckpoint(); err != nil {
		t.Fatal(err)
	}
	for ts := int64(2); ts <= 257; ts++ {
		s.Append(id, ts, math.Float64frombits(uint64(ts)))
	}
	if err = s.walSync(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(s.wal.path)
	if err != nil {
		t.Fatal(err)
	}
	tmp := s.wal.path + ".tmp"
	if err = os.Mkdir(tmp, 0700); err != nil {
		t.Fatal(err)
	}
	if err = s.walDiscard(off); err == nil {
		t.Fatal("failed replacement hidden")
	}
	if got, e := os.ReadFile(s.wal.path); e != nil || !bytes.Equal(got, before) {
		t.Fatal("old log changed on failure", e)
	}
	if err = os.Remove(tmp); err != nil {
		t.Fatal(err)
	}
	if err = s.walDiscard(off); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(s.wal.path)
	if err != nil || !bytes.Equal(got, append([]byte("MWAL\x01"), before[off:]...)) {
		t.Fatal("changed tail", err)
	}
	s.Append(id, 258, math.Copysign(0, -1))
	stopWithoutCheckpoint(s)

	// A prior process can stop after writing a temporary tail but before
	// renaming it. The published WAL still owns every outstanding sample.
	if err = os.WriteFile(tmp, got, 0600); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	if _, err = os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatal("unpublished tail left behind")
	}
	pts, err := reloaded.Query(id, 1, 258)
	if err != nil || len(pts) != 258 || pts[0].Value != 1 || !math.Signbit(pts[257].Value) {
		t.Fatal("recovery", len(pts), err)
	}
	for _, p := range pts[1:257] {
		if math.Float64bits(p.Value) != uint64(p.TS) {
			t.Fatal("tail record changed", p)
		}
	}
	if err = reloaded.Flush(); err != nil || reloaded.Persistence().WALBytes != 5 {
		t.Fatal("header-only truncation", err)
	}
	reloaded.Append(id, 259, 4)
	if err = reloaded.walSync(); err != nil {
		t.Fatal(err)
	}
	next, err := os.ReadFile(reloaded.wal.path)
	if err != nil || len(next) != 5+2+len(id)+16 || binary.LittleEndian.Uint16(next[5:]) != walMaxIDLen || binary.LittleEndian.Uint64(next[len(next)-16:]) != 259 {
		t.Fatal("append after truncation", err)
	}
}

func TestWALAlreadyCoveredByCheckpointIsReclaimed(t *testing.T) {
	opt := Options{Dir: t.TempDir()}
	s, err := Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	s.Append("already", 500, 1)
	if err = s.writeCheckpoint(); err != nil {
		t.Fatal(err)
	}
	stopWithoutCheckpoint(s)
	reloaded, err := Open(opt)
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	if err = reloaded.Flush(); err != nil || reloaded.Persistence().WALBytes != walHeader {
		t.Fatal("unreclaimed WAL", err)
	}
	rows, err := reloaded.Query("already", 500, 500)
	if err != nil || len(rows) != 1 || rows[0].Value != 1 {
		t.Fatal(rows, err)
	}
}

func TestUnknownWALHeaderNeverTruncates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, walFile)
	for _, raw := range []string{"oops", "MWAL\x02untouched", walMagic + "\x00\x00rest", walMagic + "\xff\xffrest"} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if s, err := Open(Options{Dir: dir}); err == nil {
			s.Close()
			t.Fatalf("accepted invalid WAL %q", raw)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != raw {
			t.Fatal("changed unsupported log", err)
		}
	}
}
