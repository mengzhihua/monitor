// Package scheduler runs local jobs on an interval. Actions are limited to
// registered plugin functions and the configured command allowlist.
package scheduler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid scheduled job")
	ErrNotFound = errors.New("scheduled job not found")
	ErrDenied   = errors.New("scheduled action is not allowed")
)

type Action struct {
	Kind string            `json:"kind"`
	Name string            `json:"name"`
	Args map[string]string `json:"args,omitempty"`
}

type Job struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Interval  int    `json:"interval"`
	Enabled   bool   `json:"enabled"`
	Action    Action `json:"action"`
	LastRun   int64  `json:"last_run,omitempty"`
	LastError string `json:"last_error,omitempty"`
}

type Options struct {
	Path       string
	Functions  func() []string
	Call       func(context.Context, string, map[string]string) error
	Commands   func() []string
	RunCommand func(context.Context, string) error
	Notify     func(job, reason string)
	Now        func() time.Time
}

type Store struct {
	opt  Options
	mu   sync.Mutex
	jobs []Job
}

func Open(opt Options) (*Store, error) {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	s := &Store{opt: opt}
	if opt.Path == "" {
		return s, nil
	}
	if err := os.MkdirAll(filepath.Dir(opt.Path), 0o700); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(opt.Path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &s.jobs); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) List() []Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Job, len(s.jobs))
	copy(out, s.jobs)
	return out
}

func (s *Store) Put(job Job) (Job, error) {
	if err := validateJob(job); err != nil {
		return Job{}, err
	}
	if err := s.allow(job.Action); err != nil {
		return Job{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if job.ID == "" {
		id, err := newID()
		if err != nil {
			return Job{}, err
		}
		job.ID = id
		s.jobs = append(s.jobs, job)
	} else {
		found := false
		for i, existing := range s.jobs {
			if existing.ID == job.ID {
				job.LastRun, job.LastError = existing.LastRun, existing.LastError
				s.jobs[i] = job
				found = true
				break
			}
		}
		if !found {
			return Job{}, ErrNotFound
		}
	}
	if err := s.saveLocked(); err != nil {
		return Job{}, err
	}
	return job, nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, job := range s.jobs {
		if job.ID == id {
			s.jobs = append(s.jobs[:i], s.jobs[i+1:]...)
			return s.saveLocked()
		}
	}
	return ErrNotFound
}

func (s *Store) RunNow(ctx context.Context, id string) (Job, error) {
	s.mu.Lock()
	var job Job
	found := false
	for _, item := range s.jobs {
		if item.ID == id {
			job, found = item, true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return Job{}, ErrNotFound
	}
	return s.run(ctx, job)
}

func (s *Store) Tick(ctx context.Context) {
	now := s.opt.Now().Unix()
	for _, job := range s.List() {
		if !job.Enabled {
			continue
		}
		if job.LastRun != 0 && now-job.LastRun < int64(job.Interval) {
			continue
		}
		_, _ = s.run(ctx, job)
	}
}

func (s *Store) Loop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Tick(ctx)
		}
	}
}

func (s *Store) run(ctx context.Context, job Job) (Job, error) {
	err := s.allow(job.Action)
	if err == nil {
		switch job.Action.Kind {
		case "function":
			if s.opt.Call == nil {
				err = ErrDenied
			} else {
				err = s.opt.Call(ctx, job.Action.Name, job.Action.Args)
			}
		case "command":
			if s.opt.RunCommand == nil {
				err = ErrDenied
			} else {
				err = s.opt.RunCommand(ctx, job.Action.Name)
			}
		default:
			err = ErrInvalid
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, item := range s.jobs {
		if item.ID != job.ID {
			continue
		}
		item.LastRun = s.opt.Now().Unix()
		if err != nil {
			item.LastError = err.Error()
			if s.opt.Notify != nil {
				s.opt.Notify(item.Name, item.LastError)
			}
		} else {
			item.LastError = ""
		}
		s.jobs[i] = item
		_ = s.saveLocked()
		return item, err
	}
	return job, err
}

func (s *Store) allow(action Action) error {
	switch action.Kind {
	case "function":
		if s.opt.Functions == nil {
			return ErrDenied
		}
		for _, name := range s.opt.Functions() {
			if name == action.Name {
				return nil
			}
		}
		return ErrDenied
	case "command":
		if s.opt.Commands == nil {
			return ErrDenied
		}
		for _, name := range s.opt.Commands() {
			if name == action.Name {
				return nil
			}
		}
		return ErrDenied
	default:
		return ErrInvalid
	}
}

func (s *Store) saveLocked() error {
	if s.opt.Path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(s.jobs, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.opt.Path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.opt.Path)
}

func validateJob(job Job) error {
	if job.Name == "" || utf8.RuneCountInString(job.Name) > 80 || job.Interval < 1 || job.Interval > 86400 {
		return ErrInvalid
	}
	if job.Action.Name == "" || len(job.Action.Args) > 16 {
		return ErrInvalid
	}
	for key, value := range job.Action.Args {
		if key == "" || len(key) > 64 || len(value) > 1024 {
			return ErrInvalid
		}
	}
	return nil
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
