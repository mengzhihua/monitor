package filetransfer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mengzhihua/monitor/core/internal/hostfiles"
)

const user = "alice"

func allow(string, string) bool { return true }
func request(id int, paths ...string) Request {
	return Request{ID: fmt.Sprintf("%032x", id), From: "a", To: "b", Directory: ".", Conflict: "rename", Paths: paths}
}
func wait(t *testing.T, q *Queue, id, state string) Status {
	t.Helper()
	var got Status
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		for _, job := range q.List(user) {
			if job.ID != id {
				continue
			}
			got = job
			if got.State == state {
				return got
			}
			if got.State == "done" || got.State == "failed" || got.State == "canceled" {
				t.Fatalf("want %s, got %+v", state, got)
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s, got %+v", state, got)
	return Status{}
}
func stores(t *testing.T) (string, string, Run) {
	t.Helper()
	a, b := &hostfiles.Store{Dir: t.TempDir()}, &hostfiles.Store{Dir: t.TempDir()}
	t.Cleanup(a.Close)
	t.Cleanup(b.Close)
	return a.Dir, b.Dir, func(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
		if args["overwrite"] != "" {
			t.Error("attempted overwrite")
		}
		if node == "a" && (action == "stat" || action == "list" || action == "read-chunk") {
			return a.RunContext(ctx, action, args)
		}
		if node == "b" && (action == "stat" || action == "list" || action == "mkdir" || strings.HasPrefix(action, "upload")) {
			return b.RunContext(ctx, action, args)
		}
		return nil, fmt.Errorf("unexpected call: %s/%s", node, action)
	}
}
func write(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}
func assertFile(t *testing.T, dir, name string, want []byte) {
	t.Helper()
	if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s: got %d bytes, want %d: %v", name, len(got), len(want), err)
	}
}
func start(t *testing.T, q *Queue, r Request) {
	t.Helper()
	if _, err := q.Start(user, r, allow); err != nil {
		t.Fatal(err)
	}
}

func TestConflictsAndEmptyFiles(t *testing.T) {
	a, b, run := stores(t)
	q := New(run)
	defer q.Close()
	write(t, a, "计划.txt", []byte("new"))
	write(t, a, ".settings", nil)
	write(t, b, ".settings", []byte("old"))
	write(t, b, "计划.txt", []byte("old"))
	write(t, b, "计划 (2).txt", []byte("other"))
	r := request(1, "计划.txt", ".settings")
	start(t, q, r)
	start(t, q, r)
	st := wait(t, q, r.ID, "done")
	if st.Renamed != 2 || st.Completed != 2 || st.Bytes != 3 || st.Output != "计划 (3).txt" || len(q.List(user)) != 1 {
		t.Fatalf("unexpected status: %+v", st)
	}
	assertFile(t, b, "计划 (3).txt", []byte("new"))
	assertFile(t, b, ".settings (2)", nil)
	assertFile(t, b, "计划.txt", []byte("old"))
	assertFile(t, b, "计划 (2).txt", []byte("other"))
	r.Conflict = "skip"
	if _, err := q.Start(user, r, allow); !errors.Is(err, ErrConflict) {
		t.Fatalf("ID reused with new policy: %v", err)
	}
	r.ID = request(2).ID
	start(t, q, r)
	st = wait(t, q, r.ID, "done")
	if st.Skipped != 2 || st.Total != 0 || st.Completed != 0 || st.Output != "" {
		t.Fatalf("skipped: %+v", st)
	}
}

func TestCancelResumeAndConsent(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		t.Run(fmt.Sprint("revoke=", revoke), func(t *testing.T) {
			a, b, run := stores(t)
			data := bytes.Repeat([]byte("z"), 2*hostfiles.MaxBytes+1)
			write(t, a, "first", []byte("done"))
			write(t, a, "big", data)
			blocked := make(chan struct{})
			var held, revoked, cleanupBusy atomic.Bool
			q := New(func(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
				// A foreground listing briefly takes the lock during cleanup.
				if action == "upload-cancel" && cleanupBusy.CompareAndSwap(false, true) {
					return nil, errors.New(hostfiles.ErrBusy.Error())
				}
				if action == "read-chunk" && args["offset"] == "524288" && held.CompareAndSwap(false, true) {
					close(blocked)
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return run(ctx, node, action, args)
			})
			defer q.Close()
			r := request(1, "first", "big")
			if _, err := q.Start(user, r, func(string, string) bool { return !revoked.Load() }); err != nil {
				t.Fatal(err)
			}
			select {
			case <-blocked:
			case <-time.After(8 * time.Second):
				t.Fatal("second block was not requested")
			}
			if st := q.List(user)[0]; st.Completed != 1 || st.Bytes != hostfiles.MaxBytes+4 {
				t.Fatalf("in flight: %+v", st)
			}
			next := request(2, "first")
			start(t, q, next)
			wait(t, q, next.ID, "queued")
			if err := q.Cancel("bob", r.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("cancel: %v", err)
			}
			if err := q.Cancel(user, next.ID); err != nil {
				t.Fatal(err)
			}
			q.Clear(user)
			if len(q.List(user)) != 1 {
				t.Fatal("active transfer was cleared")
			}
			if revoke {
				revoked.Store(true)
				q.Recheck(user)
			} else if err := q.Cancel(user, r.ID); err != nil {
				t.Fatal(err)
			}
			st := wait(t, q, r.ID, "canceled")
			if st.Completed != 1 || st.Bytes != 4 {
				t.Fatalf("canceled: %+v", st)
			}
			if entries, err := os.ReadDir(b); err != nil || len(entries) != 1 || entries[0].Name() != "first" {
				t.Fatalf("stage leaked: %v %v", entries, err)
			}
			assertFile(t, a, "big", data)
			if err := q.Resume(user, r.ID, func(string, string) bool { return false }); !errors.Is(err, ErrForbidden) {
				t.Fatalf("resume: %v", err)
			}
			if err := q.Resume(user, r.ID, allow); err != nil {
				t.Fatal(err)
			}
			st = wait(t, q, r.ID, "done")
			if st.Completed != 2 || st.Bytes != int64(len(data)+4) {
				t.Fatalf("resumed: %+v", st)
			}
			assertFile(t, b, "big", data)
			assertFile(t, b, "first", []byte("done"))
			if entries, _ := os.ReadDir(b); len(entries) != 2 {
				t.Fatal("resume duplicated a completed file")
			}
		})
	}
}

func TestPreflightRejectsBadSources(t *testing.T) {
	a, b, run := stores(t)
	write(t, a, "ok", []byte("good"))
	if err := os.Mkdir(filepath.Join(a, "folder"), 0700); err != nil {
		t.Fatal(err)
	}
	write(t, a, "folder/a", nil)
	for i, raw := range []string{
		`[{"kind":"file","name":"../escape"}]`,
		`[{"kind":"file","name":".monitor-upload-private"}]`,
		`[{"kind":"other","name":"link"}]`,
		`[{"kind":"file","name":"bad","size":134217729}]`,
		`[]`, `{"items":[], "partial":true}`, `null`,
	} {
		q := New(func(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
			if node == "a" && action == "list" {
				return json.RawMessage(raw), nil
			}
			return run(ctx, node, action, args)
		})
		r := request(i, "ok", "folder")
		start(t, q, r)
		wait(t, q, r.ID, "failed")
		q.Close()
		if entries, _ := os.ReadDir(b); len(entries) != 0 {
			t.Fatal("preflight failure changed the destination")
		}
	}
}

func TestChangedAndMalformedChunks(t *testing.T) {
	for _, reason := range []string{"changed", "truncated", "collision"} {
		t.Run(reason, func(t *testing.T) {
			a, b, run := stores(t)
			data := bytes.Repeat([]byte("k"), hostfiles.MaxBytes+5)
			write(t, a, "a", data)
			q := New(func(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
				if action == "read-chunk" && args["offset"] != "0" {
					if args["revision"] == "" {
						t.Error("missing revision")
					}
					switch reason {
					case "changed":
						if err := os.WriteFile(filepath.Join(a, "a"), data[:2], 0600); err != nil {
							return nil, err
						}
					case "truncated":
						return json.Marshal(map[string]any{"revision": args["revision"], "size": len(data), "data": "AQIDBA=="})
					case "collision":
						if err := os.WriteFile(filepath.Join(b, "a"), []byte("old"), 0600); err != nil {
							return nil, err
						}
					}
				}
				return run(ctx, node, action, args)
			})
			r := request(1, "a")
			start(t, q, r)
			st := wait(t, q, r.ID, "failed")
			q.Close()
			if st.Completed != 0 || st.Bytes != 0 || st.Error == "" {
				t.Fatalf("failure: %+v", st)
			}
			files, _ := os.ReadDir(b)
			if reason == "collision" {
				assertFile(t, b, "a", []byte("old"))
				if len(files) != 1 {
					t.Fatal("stage leaked")
				}
			} else if len(files) != 0 {
				t.Fatal("published a partial file")
			}
		})
	}
}

func TestValidationCapacityAndClose(t *testing.T) {
	q := New(func(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	defer q.Close()
	for _, paths := range [][]string{{"../escape"}, {"a", "a"}, {"folder", "folder/item"}, {".monitor-trash/secret"}, {"."}, {"/absolute"}, {`a\b`}, {}} {
		if _, err := q.Start(user, request(1, paths...), allow); err == nil {
			t.Fatalf("accepted %v", paths)
		}
	}
	for i := range maxPerAccount {
		start(t, q, request(i, "a"))
	}
	if _, err := q.Start(user, request(99, "a"), allow); !errors.Is(err, ErrFull) {
		t.Fatal(err)
	}
	q.Close()
	for _, st := range q.List(user) {
		if st.State != "canceled" {
			t.Fatalf("shutdown: %+v", st)
		}
	}
	if _, err := q.Start(user, request(99, "a"), allow); err == nil {
		t.Fatal("closed queue accepted work")
	}
}

func TestMixedSelectionAndLegacyListing(t *testing.T) {
	a, b, run := stores(t)
	write(t, a, "existing", []byte("input"))
	write(t, a, "new", []byte("new"))
	write(t, b, "existing", []byte("preserved"))
	// Older hosts return all directory entries when passed check_names.
	q := New(func(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
		if action == "list" {
			delete(args, "check_names")
		}
		return run(ctx, node, action, args)
	})
	defer q.Close()
	r := request(1, "existing", "new")
	r.Conflict = "skip"
	start(t, q, r)
	st := wait(t, q, r.ID, "done")
	if st.Completed != 1 || st.Skipped != 1 || st.First != "new" || st.Output != "new" {
		t.Fatalf("mixed: %+v", st)
	}
	items, err := q.Details(user, r.ID, allow)
	if err != nil || len(items) != 2 || !items[0].Skipped || items[1].Output != "new" || items[1].End != 1 {
		t.Fatalf("details: %v %v", items, err)
	}
	assertFile(t, b, "existing", []byte("preserved"))
	r = request(2, "existing")
	start(t, q, r)
	wait(t, q, r.ID, "done")
	assertFile(t, b, "existing (2)", []byte("input"))
}

func TestLostWriteAcknowledgementIsNotReplayed(t *testing.T) {
	a, b, run := stores(t)
	write(t, a, "report", []byte("original"))
	var attempts atomic.Int32
	q := New(func(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
		result, err := run(ctx, node, action, args)
		if action == "upload" {
			attempts.Add(1)
			if err == nil {
				return nil, context.DeadlineExceeded
			}
		}
		return result, err
	})
	defer q.Close()
	r := request(1, "report")
	start(t, q, r)
	st := wait(t, q, r.ID, "failed")
	if attempts.Load() != 1 || st.Completed != 0 || st.Error == "" {
		t.Fatalf("uncertain publication: %+v, %d writes", st, attempts.Load())
	}
	assertFile(t, b, "report", []byte("original"))
	assertFile(t, a, "report", []byte("original"))
}

func TestQueueLimitsParallelPairsAndHistory(t *testing.T) {
	a, _, run := stores(t)
	write(t, a, "file", nil)
	entered := make(chan string, 6)
	release := make(chan struct{})
	q := New(func(ctx context.Context, node, action string, args map[string]string) (json.RawMessage, error) {
		if node == "b" || node == "d" || node == "f" {
			select {
			case entered <- node:
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return nil, errors.New("end fixture")
		}
		return run(ctx, node, action, args)
	})
	defer q.Close()
	source := request(1, "file")
	second, third := request(2, "file"), request(3, "file")
	second.From, second.To = "c", "d"
	third.From, third.To = "e", "f"
	for _, r := range []Request{source, second, third} {
		start(t, q, r)
	}
	for range 2 {
		select {
		case id := <-entered:
			if id == "f" {
				t.Fatal("third pair bypassed worker cap")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("independent pairs did not start")
		}
	}
	wait(t, q, third.ID, "queued")
	close(release)
	for _, r := range []Request{source, second, third} {
		wait(t, q, r.ID, "failed")
	}
	for i := 4; i <= maxHistory+2; i++ {
		r := request(i, "file")
		start(t, q, r)
		wait(t, q, r.ID, "failed")
	}
	if len(q.List(user)) != maxHistory {
		t.Fatal("unbounded history")
	}
	if err := q.Cancel(user, source.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("oldest history not retired: %v", err)
	}
}
