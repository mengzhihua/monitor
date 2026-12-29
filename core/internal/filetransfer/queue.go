// Package filetransfer copies between registered hosts through the same
// rooted file operations as the desktop. It never needs a browser session,
// a spool directory on the Hub, or a connection to a client-supplied URL.
package filetransfer

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type Run func(context.Context, string, string, map[string]string) (json.RawMessage, error)
type Allowed func(from, to string) bool

type Request struct {
	ID, From, To, Directory, Conflict string
	Paths                             []string
}

// Status is a value snapshot. Do not retain complete manifests in responses.
type Status struct {
	Temporary bool   `json:"temporary,omitempty"`
	ID        string `json:"id"`
	From      string `json:"from"`
	To        string `json:"to"`
	First     string `json:"first"`
	Selected  int    `json:"selected"`
	Directory string `json:"directory"`
	Conflict  string `json:"conflict"`
	State     string `json:"state"`
	Created   int64  `json:"created"`
	Current   string `json:"current,omitempty"`
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
	Bytes     int64  `json:"bytes"`
	Size      int64  `json:"size"`
	Skipped   int    `json:"skipped"`
	Renamed   int    `json:"renamed"`
	Output    string `json:"output,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Selection is the mapping of a requested root to its final name and the
// half-open range of work it covers. The UI can update it from Completed
// without polling for paths or retaining the recursive manifest.
type Selection struct {
	Source  string `json:"source"`
	Output  string `json:"output,omitempty"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Skipped bool   `json:"skipped,omitempty"`
}

type task struct {
	created   time.Time
	stamp     string
	selection []Selection
	owner     string
	req       Request
	status    Status
	allowed   Allowed
	cancel    context.CancelFunc
	// Only the assigned worker touches the plan. Durable tasks rebuild
	// it from the source on resume and verify it against the stored stamp.
	plan []item
}

type Queue struct {
	dir     string
	log     *slog.Logger
	invalid int
	blocked bool
	mu      sync.Mutex
	run     Run
	jobs    []*task
	closed  bool
	wg      sync.WaitGroup
}

func New(run Run) *Queue { return &Queue{run: run} }

const (
	maxActive     = 16
	maxPerAccount = 6
	maxHistory    = 48
)

var (
	ErrNotFound  = errors.New("未找到传输任务")
	ErrForbidden = errors.New("传输权限已变更")
	ErrFull      = errors.New("传输队列已满，请稍后再试")
	ErrConflict  = errors.New("任务编号已用于其他传输")
)

func (t *task) active() bool { return t.cancel != nil || t.status.State == "queued" }

func (q *Queue) find(owner, id string) *task {
	for _, t := range q.jobs {
		if t.owner == owner && t.req.ID == id {
			return t
		}
	}
	return nil
}

func (q *Queue) capacity(owner string) error {
	if q.closed {
		return errors.New("传输服务已关闭")
	}
	active, personal := 0, 0
	for _, t := range q.jobs {
		if t.active() {
			active++
			if t.owner == owner {
				personal++
			}
		}
	}
	if active >= maxActive || personal >= maxPerAccount {
		return ErrFull
	}
	return nil
}

func (q *Queue) Start(owner string, req Request, allowed Allowed) (Status, error) {
	if err := req.validate(); err != nil {
		return Status{}, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if !allowed(req.From, req.To) {
		return Status{}, ErrForbidden
	}
	if t := q.find(owner, req.ID); t != nil {
		// A lost HTTP response can be retried without making another copy.
		old := t.req
		if old.From != req.From || old.To != req.To || old.Directory != req.Directory ||
			old.Conflict != req.Conflict || !slices.Equal(old.Paths, req.Paths) {
			return Status{}, ErrConflict
		}
		return t.status, nil
	}
	if err := q.capacity(owner); err != nil {
		return Status{}, err
	}
	req.Paths = slices.Clone(req.Paths)
	now := time.Now()
	t := &task{owner: owner, req: req, allowed: allowed, created: now, status: Status{
		Temporary: q.dir == "",
		ID:        req.ID, From: req.From, To: req.To, Directory: req.Directory, Conflict: req.Conflict,
		State: "queued", First: req.Paths[0], Selected: len(req.Paths), Created: now.Unix(),
	}}
	if q.dir != "" {
		if _, err := os.Lstat(filepath.Join(q.dir, t.filename())); !errors.Is(err, os.ErrNotExist) {
			return Status{}, ErrStorage
		}
	}
	if q.blocked {
		return Status{}, ErrStorage
	}
	for len(q.jobs)+q.invalid >= maxHistory {
		// Prefer retiring successes over tasks with resumable work.
		i := slices.IndexFunc(q.jobs, func(job *task) bool { return job.status.State == "done" })
		if i < 0 {
			i = slices.IndexFunc(q.jobs, func(job *task) bool { return !job.active() })
		}
		if i < 0 || q.forget(q.jobs[i]) != nil {
			return Status{}, ErrStorage
		}
		q.jobs = slices.Delete(q.jobs, i, i+1)
	}
	if err := q.save(t); err != nil {
		return Status{}, err
	}
	q.jobs = append(q.jobs, t)
	q.dispatch()
	return t.status, nil
}

func (q *Queue) List(owner string) []Status {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := []Status{}
	for _, t := range slices.Backward(q.jobs) {
		if t.owner == owner {
			out = append(out, t.status)
		}
	}
	return out
}

func (q *Queue) Details(owner, id string, allowed Allowed) ([]Selection, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	t := q.find(owner, id)
	if t == nil {
		return nil, ErrNotFound
	}
	if !allowed(t.req.From, t.req.To) {
		return nil, ErrForbidden
	}
	if t.selection != nil {
		return slices.Clone(t.selection), nil
	}
	items := make([]Selection, len(t.req.Paths))
	for i, p := range t.req.Paths {
		items[i].Source = p
	}
	return items, nil
}

func (q *Queue) Clear(owner string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	var err error
	q.jobs = slices.DeleteFunc(q.jobs, func(t *task) bool {
		if t.owner != owner || t.active() {
			return false
		}
		if q.forget(t) != nil {
			err = ErrStorage
			return false
		}
		return true
	})
	return err
}

func (q *Queue) Remove(owner, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	t := q.find(owner, id)
	if t == nil {
		return ErrNotFound
	}
	if t.active() {
		return errors.New("任务正在进行，不能移除记录")
	}
	if err := q.forget(t); err != nil {
		return err
	}
	q.jobs = slices.DeleteFunc(q.jobs, func(job *task) bool { return job == t })
	return nil
}

func (q *Queue) Resume(owner, id string, allowed Allowed) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	t := q.find(owner, id)
	if t == nil {
		return ErrNotFound
	}
	if !allowed(t.req.From, t.req.To) {
		return ErrForbidden
	}
	if t.status.State != "failed" && t.status.State != "canceled" && t.status.State != "paused" {
		return nil
	}
	if err := q.capacity(owner); err != nil {
		return err
	}
	previous := t.status
	t.status.State, t.status.Error = "queued", ""
	if err := q.save(t); err != nil {
		t.status = previous
		return err
	}
	t.allowed = allowed
	q.dispatch()
	return nil
}

func (q *Queue) stop(t *task) {
	if t.cancel != nil {
		t.status.State = "canceling"
		t.cancel()
	} else if t.active() {
		t.status.State = "canceled"
		t.allowed = nil
		if !q.closed {
			q.finish(t)
		}
	}
}

func (q *Queue) Cancel(owner, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	t := q.find(owner, id)
	if t == nil {
		return ErrNotFound
	}
	q.stop(t)
	return nil
}

// Recheck also stops queued or blocked work when consent is revoked, even
// if it is granted again before the next chunk would otherwise be sent.
func (q *Queue) Recheck(owner string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, t := range q.jobs {
		if t.owner == owner && t.active() && !t.allowed(t.req.From, t.req.To) {
			q.stop(t)
		}
	}
}

func (q *Queue) Close() {
	q.mu.Lock()
	q.closed = true
	for _, t := range q.jobs {
		q.stop(t)
	}
	q.mu.Unlock()
	q.wg.Wait()
}

// Serialize work sharing either endpoint (one staged upload per host).
// Independent pairs can transfer concurrently, with two workers in total.
func (q *Queue) dispatch() {
	if q.closed {
		return
	}
	busy := map[string]bool{}
	for _, t := range q.jobs {
		if t.cancel != nil {
			busy[t.req.From], busy[t.req.To] = true, true
		}
	}
	for _, t := range q.jobs {
		if len(busy) >= 4 {
			return
		}
		if t.status.State != "queued" || busy[t.req.From] || busy[t.req.To] {
			continue
		}
		busy[t.req.From], busy[t.req.To] = true, true
		ctx, cancel := context.WithCancel(context.Background())
		t.cancel, t.status.State = cancel, "checking"
		q.wg.Add(1)
		go q.execute(ctx, t)
	}
}

func (q *Queue) execute(ctx context.Context, t *task) {
	defer q.wg.Done()
	w := worker{ctx: ctx, q: q, task: t}
	err := w.copy()
	q.mu.Lock()
	defer q.mu.Unlock()
	switch {
	case err == nil:
		t.status.State, t.status.Current, t.plan = "done", "", nil
	case ctx.Err() != nil:
		t.status.State = "canceled"
	default:
		t.status.State, t.status.Error = "failed", message(err)
	}
	t.cancel()
	t.cancel, t.allowed = nil, nil
	// The final confirmed count already records success, including an
	// all-skipped selection. Do not rewrite that record a second time.
	if !q.closed && err != nil {
		q.finish(t)
	}
	q.dispatch()
}

func (q *Queue) finish(t *task) {
	if q.dir == "" {
		return
	}
	t.plan = nil
	if err := q.save(t); err != nil {
		t.status.Temporary = true
		q.log.Warn("transfer record not saved", "id", t.req.ID)
	}
}
