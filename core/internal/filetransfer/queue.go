// Package filetransfer copies between registered hosts through the same
// rooted file operations as the desktop. It never needs a browser session,
// a spool directory on the Hub, or a connection to a client-supplied URL.
package filetransfer

import (
	"context"
	"encoding/json"
	"errors"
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
	selection []Selection
	owner     string
	req       Request
	status    Status
	allowed   Allowed
	cancel    context.CancelFunc
	// Only the assigned worker touches the plan. After interruption keep
	// its bounded list of unpublished entries for an explicit resume.
	plan []item
}

type Queue struct {
	mu     sync.Mutex
	run    Run
	jobs   []*task
	closed bool
	wg     sync.WaitGroup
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
	t := &task{owner: owner, req: req, allowed: allowed, status: Status{
		ID: req.ID, From: req.From, To: req.To, Directory: req.Directory, Conflict: req.Conflict,
		State: "queued", First: req.Paths[0], Selected: len(req.Paths), Created: time.Now().Unix(),
	}}
	for len(q.jobs) >= maxHistory {
		i := slices.IndexFunc(q.jobs, func(job *task) bool { return !job.active() })
		q.jobs = slices.Delete(q.jobs, i, i+1)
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

func (q *Queue) Clear(owner string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = slices.DeleteFunc(q.jobs, func(t *task) bool {
		return t.owner == owner && !t.active()
	})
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
	if t.status.State != "failed" && t.status.State != "canceled" {
		return nil
	}
	if err := q.capacity(owner); err != nil {
		return err
	}
	t.allowed = allowed
	t.status.State, t.status.Error = "queued", ""
	q.dispatch()
	return nil
}

func (t *task) stop() {
	if t.cancel != nil {
		t.status.State = "canceling"
		t.cancel()
	} else if t.active() {
		t.status.State = "canceled"
		t.allowed = nil
	}
}

func (q *Queue) Cancel(owner, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	t := q.find(owner, id)
	if t == nil {
		return ErrNotFound
	}
	t.stop()
	return nil
}

// Recheck also stops queued or blocked work when consent is revoked, even
// if it is granted again before the next chunk would otherwise be sent.
func (q *Queue) Recheck(owner string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, t := range q.jobs {
		if t.owner == owner && t.active() && !t.allowed(t.req.From, t.req.To) {
			t.stop()
		}
	}
}

func (q *Queue) Close() {
	q.mu.Lock()
	q.closed = true
	for _, t := range q.jobs {
		t.stop()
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
	q.dispatch()
}
