package scheduler

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestTickCallsRegisteredFunction(t *testing.T) {
	called := ""
	store, err := Open(Options{
		Path:      filepath.Join(t.TempDir(), "jobs.json"),
		Functions: func() []string { return []string{"plugin.panel.ping"} },
		Call: func(_ context.Context, name string, _ map[string]string) error {
			called = name
			return nil
		},
		Now: func() time.Time { return time.Unix(100, 0) },
	})
	if err != nil {
		t.Fatal(err)
	}
	job, err := store.Put(Job{Name: "ping", Interval: 30, Enabled: true, Action: Action{Kind: "function", Name: "plugin.panel.ping"}})
	if err != nil {
		t.Fatal(err)
	}
	store.Tick(context.Background())
	if called != "plugin.panel.ping" {
		t.Fatalf("function not called: %q", called)
	}
	if store.List()[0].LastRun != 100 || store.List()[0].ID != job.ID {
		t.Fatalf("job not recorded: %+v", store.List())
	}
}

func TestRejectsUnknownCommandAndNotifiesFailure(t *testing.T) {
	var notified string
	store, err := Open(Options{
		Commands:   func() []string { return []string{"echo-ok"} },
		RunCommand: func(context.Context, string) error { return errors.New("boom") },
		Notify:     func(job, reason string) { notified = job + ":" + reason },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(Job{Name: "bad", Interval: 10, Enabled: true, Action: Action{Kind: "command", Name: "rm-rf"}}); !errors.Is(err, ErrDenied) {
		t.Fatalf("unknown command: %v", err)
	}
	job, err := store.Put(Job{Name: "echo", Interval: 10, Enabled: true, Action: Action{Kind: "command", Name: "echo-ok"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RunNow(context.Background(), job.ID); err == nil {
		t.Fatal("failing command succeeded")
	}
	if notified != "echo:boom" {
		t.Fatalf("failure was not notified: %q", notified)
	}
}
