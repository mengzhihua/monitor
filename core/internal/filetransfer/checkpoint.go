package filetransfer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// One private file per transfer. A compact header fixes the user's selection,
// final names and manifest fingerprint before publication. Each confirmed
// item appends just its cumulative byte count, never a chunk or a file list.
const maxHeader = 256 << 10
const maxRecord = maxHeader + 1 + maxEntries*11

var ErrStorage = errors.New("传输进度无法保存，请检查 Hub 数据目录权限和剩余空间")

type record struct {
	Version   int
	Owner     string
	Request   Request
	Status    Status
	Selection []Selection
	Stamp     string
	Created   int64
}

func (t *task) filename() string {
	return fmt.Sprintf("%x.job", sha256.Sum256([]byte(t.owner+"\x00"+t.req.ID)))
}

// Resolve existing ancestors even when the configured file root has not
// been created yet. Never put recovery data in a user-browsable directory.
func resolved(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	rest := ""
	for {
		if _, err := os.Lstat(abs); !errors.Is(err, os.ErrNotExist) {
			root, err := filepath.EvalSymlinks(abs)
			return filepath.Join(root, rest), err
		}
		if filepath.Dir(abs) == abs {
			return "", os.ErrNotExist
		}
		rest = filepath.Join(filepath.Base(abs), rest)
		abs = filepath.Dir(abs)
	}
}

// Open restores records only. Workers must never start during recovery.
func Open(run Run, dataDir, fileRoot string, log *slog.Logger) *Queue {
	q := New(run)
	if dataDir == "" {
		return q
	}
	q.log = log
	dir := filepath.Join(dataDir, "transfer-queue")
	base, err := resolved(dir)
	if err != nil || fileRoot != "" && overlaps(base, fileRoot) {
		log.Warn("transfer recovery disabled: no private storage outside file root")
		return q
	}
	q.dir = dir
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return q
	}
	if err != nil || !info.IsDir() {
		q.blocked = true
		log.Warn("transfer recovery directory unavailable")
		return q
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		q.blocked = true
		log.Warn("cannot read transfer recovery directory")
		return q
	}
	for _, f := range files {
		name := f.Name()
		id := strings.TrimSuffix(strings.TrimPrefix(name, ".saving-"), ".job")
		if len(id) != 64 {
			continue
		}
		if _, err := hex.DecodeString(id); err != nil {
			continue
		}
		if name == ".saving-"+id+".job" && f.Type().IsRegular() {
			_ = os.Remove(filepath.Join(dir, name))
			continue
		}
		if name != id+".job" {
			continue
		}
		if len(q.jobs)+q.invalid >= maxHistory {
			q.blocked = true
			log.Warn("transfer record count exceeds limit")
			break
		}
		var t *task
		if f.Type().IsRegular() {
			t = readRecord(dir, name)
		}
		if t == nil {
			q.invalid++
			log.Warn("ignored invalid transfer checkpoint", "record", name)
			continue
		}
		q.jobs = append(q.jobs, t)
	}
	slices.SortFunc(q.jobs, func(a, b *task) int { return a.created.Compare(b.created) })
	return q
}

// PrivateDir is shared with the local receiver for its single staging receipt.
func (q *Queue) PrivateDir() string {
	if q.blocked {
		return ""
	}
	return q.dir
}

func overlaps(dir, files string) bool {
	root, err := resolved(files)
	if err != nil {
		return true
	}
	for _, pair := range [][2]string{{root, dir}, {dir, root}} {
		if rel, err := filepath.Rel(strings.ToLower(pair[0]), strings.ToLower(pair[1])); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

func readRecord(dir, name string) *task {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxRecord+1))
	if err != nil || len(raw) > maxRecord {
		return nil
	}
	header, tail, ok := bytes.Cut(raw, []byte{'\n'})
	var r record
	if !ok || len(header) > maxHeader || json.Unmarshal(header, &r) != nil || r.Version != 1 || r.Owner == "" || r.Request.validate() != nil {
		return nil
	}
	t := &task{req: r.Request, owner: r.Owner, selection: r.Selection, status: r.Status, stamp: r.Stamp, created: time.Unix(0, r.Created)}
	s := &t.status
	if t.filename() != name || s.ID != t.req.ID || s.From != t.req.From || s.To != t.req.To ||
		s.Directory != t.req.Directory || s.Conflict != t.req.Conflict || s.Selected != len(t.req.Paths) ||
		s.Total < 0 || s.Total > maxEntries || s.Completed < 0 || s.Completed > s.Total ||
		s.Bytes < 0 || s.Bytes > s.Size || s.Size > maxBytes {
		return nil
	}
	if t.stamp != "" || t.selection != nil || s.Total != 0 {
		if len(t.stamp) != 64 || len(t.selection) != len(t.req.Paths) {
			return nil
		}
		n := 0
		for i, sel := range t.selection {
			if sel.Source != t.req.Paths[i] {
				return nil
			}
			if sel.Skipped {
				if sel.Output != "" {
					return nil
				}
				continue
			}
			if !valid(sel.Output) || sel.Output == "." || path.Dir(sel.Output) != t.req.Directory || sel.Start != n || sel.End <= n {
				return nil
			}
			n = sel.End
		}
		if n != s.Total {
			return nil
		}
	}
	for len(tail) > 0 {
		line, next, complete := bytes.Cut(tail, []byte{'\n'})
		if !complete {
			break
		} // Never count a torn last append.
		value, err := strconv.ParseInt(string(line), 10, 64)
		if err != nil || value < s.Bytes || value > s.Size || s.Completed >= s.Total {
			return nil
		}
		s.Completed++
		s.Bytes = value
		tail = next
	}
	switch s.State {
	case "queued", "checking", "copying", "canceling", "paused":
		s.State = "paused"
		s.Current = ""
		if t.stamp != "" && s.Completed == s.Total && s.Bytes == s.Size {
			s.State = "done"
		}
	case "done":
		if t.stamp == "" || s.Completed != s.Total || s.Bytes != s.Size {
			return nil
		}
	case "failed", "canceled":
	default:
		return nil
	}
	return t
}

func (q *Queue) save(t *task) error {
	if q.dir == "" {
		return nil
	}
	if q.blocked {
		return ErrStorage
	}
	status := t.status
	status.Temporary = false
	b, err := json.Marshal(record{1, t.owner, t.req, status, t.selection, t.stamp, t.created.UnixNano()})
	if err != nil || len(b) > maxHeader {
		return ErrStorage
	}
	if os.MkdirAll(q.dir, 0700) != nil {
		return ErrStorage
	}
	info, err := os.Lstat(q.dir)
	if err != nil || !info.IsDir() {
		return ErrStorage
	}
	f, err := os.OpenFile(filepath.Join(q.dir, ".saving-"+t.filename()), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return ErrStorage
	}
	defer os.Remove(f.Name())
	// Queued and terminal metadata need atomic replacement. Flush the
	// manifest before any target changes, never once per item or chunk.
	if _, err = f.Write(append(b, '\n')); err == nil && status.State == "checking" {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return ErrStorage
	}
	if os.Rename(f.Name(), filepath.Join(q.dir, t.filename())) != nil {
		return ErrStorage
	}
	t.status.Temporary = false
	return nil
}

func (q *Queue) forget(t *task) error {
	if q.dir == "" {
		return nil
	}
	// Windows can return ErrNotExist for a child of a regular file.
	// Treat a missing job as cleared only inside an intact queue directory.
	info, err := os.Lstat(q.dir)
	if err != nil || !info.IsDir() {
		return ErrStorage
	}
	name := filepath.Join(q.dir, t.filename())
	info, err = os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() || os.Remove(name) != nil {
		return ErrStorage
	}
	return nil
}

func (w *worker) checkpoint(size int64) error {
	if w.q.dir == "" {
		return nil
	}
	name := filepath.Join(w.q.dir, w.filename())
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return ErrStorage
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return ErrStorage
	}
	_, err = fmt.Fprintln(f, size)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return ErrStorage
	}
	return nil
}
