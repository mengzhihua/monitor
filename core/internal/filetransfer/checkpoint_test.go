package filetransfer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRecoveryPreservesProgressAndChoice(t *testing.T) {
	for _, change := range []string{"resume", "source", "destination", "collision"} {
		t.Run(change, func(t *testing.T) {
			a, b, run := stores(t)
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(a, "dir"), 0700); err != nil {
				t.Fatal(err)
			}
			write(t, a, "dir/a", []byte("private payload"))
			write(t, a, "dir/b", []byte("second"))
			write(t, b, "dir", []byte("already here"))
			write(t, a, "last", nil)
			blocked := make(chan struct{})
			q := Open(func(ctx context.Context, node, op string, args map[string]string) (json.RawMessage, error) {
				if op == "read-chunk" && args["path"] == "dir/b" {
					close(blocked)
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return run(ctx, node, op, args)
			}, dir, a, slog.Default())
			defer q.Close()
			r := request(1, "dir")
			start(t, q, r)
			select {
			case <-blocked:
			case <-time.After(20 * time.Second):
				t.Fatal("worker stalled")
			}
			next := request(2, "last")
			start(t, q, next)
			if err := q.Remove(user, r.ID); err == nil {
				t.Fatal("removed running job")
			}
			q.Close()
			jobDir := filepath.Join(dir, "transfer-queue")
			files, err := os.ReadDir(jobDir)
			if err != nil || len(files) != 2 {
				t.Fatalf("records %v %v", files, err)
			}
			for _, f := range files {
				info, err := f.Info()
				if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
					t.Fatalf("unexpected record permissions: %v %v", info, err)
				}
				data, err := os.ReadFile(filepath.Join(jobDir, f.Name()))
				if err != nil || bytes.Contains(data, []byte("private payload")) || len(data) > 2048 {
					t.Fatal("recovery record not compact or contains file data")
				}
			}
			dest := filepath.Join(b, "dir (2)")
			original, err := os.Stat(filepath.Join(dest, "a"))
			if err != nil {
				t.Fatal(err)
			}
			restored := Open(run, dir, a, slog.Default())
			defer restored.Close()
			jobs := restored.List(user)
			if len(jobs) != 2 || jobs[0].ID != next.ID || jobs[0].State != "paused" || jobs[1].State != "paused" || jobs[1].Completed != 2 || jobs[1].Bytes != 15 || jobs[1].Output != "dir (2)" {
				t.Fatalf("bad recovery %+v", jobs)
			}
			if len(restored.List("other")) != 0 || !errors.Is(restored.Remove("other", r.ID), ErrNotFound) {
				t.Fatal("account isolation")
			}
			if err := restored.Resume(user, r.ID, func(string, string) bool { return false }); !errors.Is(err, ErrForbidden) {
				t.Fatal(err)
			}
			if st, err := restored.Start(user, r, allow); err != nil || st.State != "paused" {
				t.Fatal("duplicate started work")
			}
			if err := restored.Remove(user, next.ID); err != nil {
				t.Fatal(err)
			}
			switch change {
			case "source":
				write(t, a, "dir/b", []byte("longer than before"))
			case "destination":
				write(t, dest, "a", []byte("changed"))
			case "collision":
				write(t, dest, "b", []byte("unrelated"))
			}
			if err := restored.Resume(user, r.ID, allow); err != nil {
				t.Fatal(err)
			}
			state := "failed"
			if change == "resume" {
				state = "done"
			}
			got := wait(t, restored, r.ID, state)
			if change == "resume" {
				assertFile(t, dest, "b", []byte("second"))
				after, err := os.Stat(filepath.Join(dest, "a"))
				if err != nil || !os.SameFile(after, original) || !original.ModTime().Equal(after.ModTime()) {
					t.Fatal("previously committed file rewritten")
				}
			} else if change == "collision" {
				assertFile(t, dest, "b", []byte("unrelated"))
			} else if _, err := os.Stat(filepath.Join(dest, "b")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("published after change")
			}
			if entries, _ := os.ReadDir(b); len(entries) != 2 {
				t.Fatal("unexpected extra copy")
			}
			restored.Close()
			again := Open(run, dir, a, slog.Default())
			defer again.Close()
			if jobs := again.List(user); len(jobs) != 1 || jobs[0].State != state || jobs[0].Completed != got.Completed {
				t.Fatalf("lost result %+v", jobs)
			}
			if err := again.Clear(user); err != nil {
				t.Fatal(err)
			}
			if entries, err := os.ReadDir(jobDir); err != nil || len(entries) != 0 {
				t.Fatal("checkpoints not cleared")
			}
			assertFile(t, b, "dir", []byte("already here"))
		})
	}
}

func TestRecoveryIsolationAndCorruption(t *testing.T) {
	a, b, run := stores(t)
	write(t, a, "hello", []byte("text"))
	volatile := Open(run, b, b, slog.Default())
	defer volatile.Close()
	r := request(1, "hello")
	start(t, volatile, r)
	if !wait(t, volatile, r.ID, "done").Temporary {
		t.Fatal("exposed storage")
	}
	if _, err := os.Stat(filepath.Join(b, "transfer-queue")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrote records in user share")
	}
	dir := t.TempDir()
	q := Open(run, dir, a, slog.Default())
	if _, err := os.Stat(q.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("idle storage created")
	}
	start(t, q, r)
	wait(t, q, r.ID, "done")
	q.Close()
	bad := request(2, "hello")
	name := (&task{owner: user, req: bad}).filename()
	write(t, q.dir, name, []byte("{"))
	stale := ".saving-" + name
	write(t, q.dir, stale, nil)
	write(t, q.dir, ".saving-unrelated", nil)
	restored := Open(run, dir, a, slog.Default())
	defer restored.Close()
	if len(restored.List(user)) != 1 {
		t.Fatal("a corrupt record hid healthy records")
	}
	if _, err := restored.Start(user, bad, allow); !errors.Is(err, ErrStorage) {
		t.Fatal("replaced damaged record")
	}
	if _, err := os.Stat(filepath.Join(q.dir, stale)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("temporary record leaked")
	}
	assertFile(t, q.dir, ".saving-unrelated", nil)
	if err := os.Rename(q.dir, q.dir+".old"); err != nil {
		t.Fatal(err)
	}
	if err := restored.Remove(user, r.ID); !errors.Is(err, ErrStorage) || len(restored.List(user)) != 1 {
		t.Fatal("missing queue must not discard a recoverable job")
	}
	write(t, dir, "transfer-queue", []byte("blocked"))
	if _, err := restored.Start(user, request(3, "hello"), allow); !errors.Is(err, ErrStorage) {
		t.Fatal("write without storage")
	}
	if err := restored.Clear(user); !errors.Is(err, ErrStorage) || len(restored.List(user)) != 1 {
		t.Fatal("claimed failed clear succeeded")
	}
	if err := os.Remove(q.dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(q.dir+".old", q.dir); err != nil {
		t.Fatal(err)
	}
	if err := restored.Clear(user); err != nil || len(restored.List(user)) != 0 {
		t.Fatal("clear did not recover after restoring storage")
	}
	assertFile(t, q.dir, name, []byte("{"))
}

func TestRecoveryBoundedHistory(t *testing.T) {
	a, _, run := stores(t)
	dir := t.TempDir()
	write(t, a, "small", nil)
	q := Open(run, dir, a, slog.Default())
	recoverable := request(100, "unavailable")
	start(t, q, recoverable)
	wait(t, q, recoverable.ID, "failed")
	for i := range maxHistory + 3 {
		r := request(i, "small")
		r.Conflict = "skip"
		start(t, q, r)
		wait(t, q, r.ID, "done")
	}
	q.Close()
	entries, err := os.ReadDir(q.dir)
	if err != nil || len(entries) != maxHistory {
		t.Fatalf("files %d: %v", len(entries), err)
	}
	for _, f := range entries {
		if !strings.HasSuffix(f.Name(), ".job") {
			t.Fatal(f.Name())
		}
	}
	restored := Open(run, dir, a, slog.Default())
	defer restored.Close()
	jobs := restored.List(user)
	if len(jobs) != maxHistory || jobs[len(jobs)-1].ID != recoverable.ID || jobs[len(jobs)-2].ID != request(4).ID {
		t.Fatal("eviction order")
	}
}
