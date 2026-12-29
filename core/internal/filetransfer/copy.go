package filetransfer

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/mengzhihua/monitor/core/internal/hostfiles"
)

type worker struct {
	*task
	q       *Queue
	ctx     context.Context
	scratch []byte
}

func (w *worker) current(name string) {
	w.q.mu.Lock()
	w.status.Current = name
	w.q.mu.Unlock()
}

func (w *worker) call(node, action string, args map[string]string) (json.RawMessage, error) {
	parent := w.ctx
	cleanup := action == "upload-cancel"
	if cleanup {
		var cancel context.CancelFunc
		parent, cancel = context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
	}
	for attempt := 0; ; attempt++ {
		if err := parent.Err(); err != nil {
			return nil, err
		}
		if !cleanup && !w.allowed(w.req.From, w.req.To) {
			return nil, ErrForbidden
		}
		ctx := parent
		// Finish the current mutation so cancellation cannot lose a staging
		// handle or mistake a confirmed write for an unpublished item.
		if !cleanup && action != "read-chunk" && action != "stat" && action != "list" {
			ctx = context.WithoutCancel(ctx)
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		result, err := w.q.run(ctx, node, action, args)
		cancel()
		if !hostfiles.WaitIfBusy(parent, err, attempt) {
			return result, err
		}
	}
}

func (w *worker) copy() error {
	if len(w.plan) == 0 {
		p, err := w.prepare()
		if err != nil {
			return err
		}
		stamp := hex.EncodeToString(p.fingerprint.Sum(nil))
		if w.stamp != "" {
			if stamp != w.stamp || !slices.Equal(w.selection, p.selection) || len(p.items) != w.status.Total || p.bytes != w.status.Size {
				return errors.New("来源清单已变化，请核对目标并重新选择文件")
			}
			if err := w.verifyCompleted(p.items); err != nil {
				return err
			}
		}
		w.plan = p.items
		w.q.mu.Lock()
		w.stamp = stamp
		w.selection = p.selection
		w.status.Total, w.status.Size = len(p.items), p.bytes
		w.status.Skipped, w.status.Renamed = p.skipped, p.renamed
		if len(p.items) > 0 {
			w.status.First, w.status.Output = p.items[0].from, p.items[0].to
		}
		// Only this worker can change the manifest. Snapshot status so the
		// disk flush before publication never blocks listing or cancellation.
		snapshot := *w.task
		w.q.mu.Unlock()
		if err = w.q.save(&snapshot); err != nil {
			return err
		}
	}
	w.q.mu.Lock()
	if w.ctx.Err() != nil {
		w.q.mu.Unlock()
		return w.ctx.Err()
	}
	w.status.State = "copying"
	completed, bytes := w.status.Completed, w.status.Bytes
	w.q.mu.Unlock()
	for _, entry := range w.plan[completed:] {
		w.current(entry.from)
		var err error
		if entry.size < 0 {
			_, err = w.call(w.req.To, "mkdir", map[string]string{"path": entry.to})
		} else {
			err = w.file(entry, bytes)
		}
		w.q.mu.Lock()
		if err == nil {
			w.status.Completed++
			bytes += max(0, entry.size)
		}
		w.status.Bytes = bytes // Discard progress for an unpublished partial file.
		w.q.mu.Unlock()
		if err == nil {
			err = w.checkpoint(bytes)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *worker) file(entry item, base int64) error {
	dst, src := w.req.To, w.req.From
	var id, revision string
	if entry.size > hostfiles.MaxBytes {
		// A retry of this exact task may replace its own unfinished stage.
		key := sha256.Sum256(fmt.Appendf(nil, "%s/%d/%s", w.filename(), w.created.UnixNano(), entry.to))
		raw, err := w.call(dst, "upload-start", map[string]string{
			"path": entry.to, "size": strconv.FormatInt(entry.size, 10), "transfer_key": hex.EncodeToString(key[:]),
		})
		if err != nil {
			return err
		}
		if json.Unmarshal(raw, &id) != nil || id == "" || len(id) > 256 {
			return errors.New("目标主机未提供有效的上传编号")
		}
		defer func() {
			if id != "" {
				// An issued stage may only be canceled, even after opt-out.
				_, _ = w.call(dst, "upload-cancel", map[string]string{"path": entry.to, "id": id})
			}
		}()
	}
	for offset := int64(0); ; {
		at := strconv.FormatInt(offset, 10)
		raw, err := w.call(src, "read-chunk", map[string]string{"path": entry.from, "offset": at, "revision": revision})
		if err != nil {
			return err
		}
		var chunk struct {
			Size     *int64  `json:"size"`
			Data     *string `json:"data"`
			Revision string  `json:"revision"`
		}
		if json.Unmarshal(raw, &chunk) != nil || chunk.Size == nil || *chunk.Size != entry.size ||
			chunk.Data == nil || chunk.Revision == "" || len(chunk.Revision) > 512 ||
			revision != "" && chunk.Revision != revision {
			return errors.New("源文件已变化或主机未返回完整的版本信息")
		}
		revision = chunk.Revision
		n := int(min(entry.size-offset, hostfiles.MaxBytes))
		if len(*chunk.Data) != base64.StdEncoding.EncodedLen(n) {
			return errors.New("文件块长度不匹配")
		}
		if w.scratch == nil {
			w.scratch = make([]byte, hostfiles.MaxBytes+2)
		}
		if length, err := base64.StdEncoding.Strict().Decode(w.scratch, []byte(*chunk.Data)); err != nil || length != n {
			return errors.New("来源文件块无效")
		}
		if id == "" {
			_, err = w.call(dst, "upload", map[string]string{"path": entry.to, "data": *chunk.Data})
			return err
		}
		_, err = w.call(dst, "upload-chunk", map[string]string{"path": entry.to, "id": id, "offset": at, "data": *chunk.Data})
		if err != nil {
			return err
		}
		offset += int64(n)
		if offset == entry.size {
			break
		}
		w.q.mu.Lock()
		w.status.Bytes = base + offset
		w.q.mu.Unlock()
	}
	_, err := w.call(dst, "upload-finish", map[string]string{"path": entry.to, "id": id})
	if err == nil {
		id = ""
	}
	return err
}

// Never recreate a missing completed item or merge a renamed folder again.
func (w *worker) verifyCompleted(items []item) error {
	var n int64
	for _, item := range items[:w.status.Completed] {
		raw, err := w.call(w.req.To, "stat", map[string]string{"path": item.to, "shallow": "1"})
		if err != nil {
			return err
		}
		var st hostfiles.Stat
		if json.Unmarshal(raw, &st) != nil || st.Path != item.to || item.size < 0 && st.Kind != "folder" ||
			item.size >= 0 && (st.Kind != "file" || st.Size != item.size) {
			return errors.New("已复制的目标项目已变化，请先核对目标目录")
		}
		n += max(0, item.size)
	}
	if n != w.status.Bytes {
		return errors.New("恢复进度与清单不符，请核对目标目录")
	}
	return nil
}
