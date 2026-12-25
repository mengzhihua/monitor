// Package downloads fetches HTTP(S) files into the host file root.
package downloads

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxBytes = 128 << 20

type Job struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Path    string `json:"path"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Written int64  `json:"written"`
}

type Store struct {
	dir    string
	client *http.Client
	mu     sync.Mutex
	jobs   map[string]*running
}

type running struct {
	Job
	cancel context.CancelFunc
}

func New(dir string) *Store {
	return &Store{
		dir: dir,
		client: &http.Client{
			Timeout: 2 * time.Minute,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return errors.New("只允许 HTTP 或 HTTPS 下载")
				}
				if len(via) >= 5 {
					return errors.New("重定向过多")
				}
				return nil
			},
		},
		jobs: map[string]*running{},
	}
}

func (s *Store) List() []Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Job, 0, len(s.jobs))
	for _, job := range s.jobs {
		out = append(out, job.Job)
	}
	return out
}

func (s *Store) Start(rawURL, dest string) (Job, error) {
	if s == nil || s.dir == "" {
		return Job{}, errors.New("此主机未配置文件目录")
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return Job{}, errors.New("只允许 HTTP 或 HTTPS 下载")
	}
	if dest == "" {
		dest = path.Base(parsed.Path)
	}
	dest = strings.TrimPrefix(filepath.ToSlash(dest), "/")
	if dest == "" || dest == "." || !valid(dest) {
		return Job{}, errors.New("无效保存路径")
	}
	id, err := jobID()
	if err != nil {
		return Job{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	item := &running{Job: Job{ID: id, URL: parsed.String(), Path: dest, State: "running"}, cancel: cancel}
	s.mu.Lock()
	s.jobs[id] = item
	s.mu.Unlock()
	go s.fetch(ctx, item)
	return item.Job, nil
}

func (s *Store) Cancel(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobs[id]
	if job == nil {
		return errors.New("下载任务不存在")
	}
	if job.State == "running" {
		job.cancel()
		job.State = "canceled"
	}
	return nil
}

func (s *Store) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, job := range s.jobs {
		if job.State == "running" {
			job.cancel()
			job.State = "canceled"
		}
	}
}

func (s *Store) fetch(ctx context.Context, item *running) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, item.URL, nil)
	if err != nil {
		s.finish(item, "failed", err.Error())
		return
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.finish(item, stateOf(ctx), err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.finish(item, "failed", resp.Status)
		return
	}
	if resp.ContentLength > maxBytes {
		s.finish(item, "failed", "文件超过 128 MiB")
		return
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		s.finish(item, "failed", err.Error())
		return
	}
	defer root.Close()
	if parent := filepath.Dir(filepath.FromSlash(item.Path)); parent != "." {
		if err := root.MkdirAll(parent, 0o750); err != nil {
			s.finish(item, "failed", err.Error())
			return
		}
	}
	tmp := item.Path + ".part"
	file, err := root.OpenFile(filepath.FromSlash(tmp), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		s.finish(item, "failed", "目标已存在或无法写入")
		return
	}
	written, err := io.Copy(file, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil || written > maxBytes {
		_ = root.Remove(filepath.FromSlash(tmp))
		if written > maxBytes {
			s.finish(item, "failed", "文件超过 128 MiB")
			return
		}
		s.finish(item, stateOf(ctx), err.Error())
		return
	}
	if _, err := root.Lstat(filepath.FromSlash(item.Path)); err == nil {
		_ = root.Remove(filepath.FromSlash(tmp))
		s.finish(item, "failed", "目标已存在")
		return
	}
	if err := root.Rename(filepath.FromSlash(tmp), filepath.FromSlash(item.Path)); err != nil {
		_ = root.Remove(filepath.FromSlash(tmp))
		s.finish(item, "failed", err.Error())
		return
	}
	s.mu.Lock()
	item.Written, item.Size, item.State = written, written, "done"
	s.mu.Unlock()
}

func (s *Store) finish(item *running, state, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.State == "canceled" {
		return
	}
	item.State = state
	item.Error = reason
}

func stateOf(ctx context.Context) string {
	if ctx.Err() != nil {
		return "canceled"
	}
	return "failed"
}

func valid(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, ".monitor-") {
			return false
		}
	}
	return !strings.ContainsAny(p, "\\:\x00") && filepath.IsLocal(filepath.FromSlash(p))
}

func jobID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
