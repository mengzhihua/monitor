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
	"sort"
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
	cancel  context.CancelFunc
	started time.Time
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
	sort.Slice(out, func(i, j int) bool {
		return s.jobs[out[i].ID].started.After(s.jobs[out[j].ID].started)
	})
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
	// The task list is shared by administrators. Never publish signed URLs,
	// credentials or query strings. Only this request needs the full URL.
	source := parsed.String()
	job := Job{ID: id, URL: parsed.Scheme + "://" + parsed.Host, Path: dest, State: "running"}
	item := &running{Job: job, cancel: cancel, started: time.Now()}
	s.mu.Lock()
	s.jobs[id] = item
	s.mu.Unlock()
	go s.fetch(ctx, item, source)
	return job, nil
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

func (s *Store) fetch(ctx context.Context, item *running, source string) {
	defer item.cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		s.finish(item, "failed", "无法创建下载请求")
		return
	}
	resp, err := s.client.Do(req)
	if err != nil {
		// url.Error includes the complete request URL.
		var failure *url.Error
		if errors.As(err, &failure) {
			err = failure.Err
		}
		s.finish(item, stateOf(ctx), err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.finish(item, "failed", http.StatusText(resp.StatusCode))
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
	// Use the same private staging namespace and no-replace publication as
	// file uploads. Pin the directory so a rename cannot redirect cleanup.
	dir, err := root.OpenRoot(filepath.Dir(filepath.FromSlash(item.Path)))
	if err != nil {
		s.finish(item, "failed", "无法打开目标目录")
		return
	}
	defer dir.Close()
	tmp := ".monitor-upload-" + rand.Text()
	file, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		s.finish(item, "failed", "无法创建临时文件")
		return
	}
	defer dir.Remove(tmp)
	s.mu.Lock()
	item.Size = max(0, resp.ContentLength)
	s.mu.Unlock()
	progress := &progressWriter{dst: file, update: func(n int64) {
		s.mu.Lock()
		item.Written = n
		s.mu.Unlock()
	}}
	written, err := io.Copy(progress, io.LimitReader(resp.Body, maxBytes+1))
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		s.finish(item, stateOf(ctx), err.Error())
		return
	}
	if written > maxBytes {
		s.finish(item, "failed", "文件超过 128 MiB")
		return
	}
	// Cancel and publish have one order. A successful cancellation must
	// never be followed by a visible file and a state change to done.
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.State != "running" {
		return
	}
	if err := dir.Link(tmp, filepath.Base(filepath.FromSlash(item.Path))); err != nil {
		item.State, item.Error = "failed", "目标已存在或无法写入"
		return
	}
	item.Written, item.Size, item.State = written, written, "done"
}

type progressWriter struct {
	dst     io.Writer
	update  func(int64)
	written int64
	next    time.Time
}

func (w *progressWriter) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	w.written += int64(n)
	if now := time.Now(); !now.Before(w.next) {
		w.update(w.written)
		w.next = now.Add(500 * time.Millisecond)
	}
	return n, err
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
		if part == "" || part == "." || part == ".." || strings.HasPrefix(strings.ToLower(part), ".monitor-") {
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
