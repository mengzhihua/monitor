package tsdb

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
)

// Keep the v1 format so both older servers and pre-upgrade backups can read
// every full-resolution timestamp and float. The WAL is synced once per
// second when changed, and before discarding checkpointed records.
const (
	walFile     = "wal.v1"
	walMagic    = "MWAL\x01"
	walHeader   = 5
	walMaxIDLen = 4096
	walBuffer   = 64 << 10 // larger than the largest legal record
)

type walLog struct {
	mu    sync.Mutex
	path  string
	f     *os.File
	bw    *bufio.Writer
	dirty bool
}

// Replay and locate the end of the last complete record in one buffered
// pass. Only an incomplete tail is discarded. Never truncate on an I/O error.
func (s *Store) openWAL() (*walLog, error) {
	path := filepath.Join(s.opt.Dir, walFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0640)
	if err != nil {
		return nil, err
	}
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	end, err := s.replayWAL(f, st.Size())
	if err != nil {
		return nil, err
	}
	dirty := end != st.Size() || end == 0
	if end < st.Size() {
		if err = f.Truncate(end); err != nil {
			return nil, err
		}
	}
	if end == 0 {
		if _, err = f.WriteAt([]byte(walMagic), 0); err != nil {
			return nil, err
		}
	}
	if _, err = f.Seek(0, io.SeekEnd); err != nil {
		return nil, err
	}
	// A crash before the rename leaves an unused tail beside the complete
	// log. Do not follow links or truncate a possibly aliased file.
	tmp := path + ".tmp"
	if info, e := os.Lstat(tmp); e == nil && info.Mode().IsRegular() && st.Size() >= walHeader {
		if e = os.Remove(tmp); e != nil {
			s.log.Warn("tsdb: pending WAL cleanup", "err", e)
		}
	}
	w := &walLog{path: path, f: f, bw: bufio.NewWriterSize(f, walBuffer), dirty: dirty}
	f = nil // owned by w
	return w, nil
}

func (s *Store) replayWAL(f *os.File, size int64) (int64, error) {
	if size < walHeader {
		return 0, nil
	}
	r := bufio.NewReaderSize(f, walBuffer)
	header, err := r.Peek(walHeader)
	if err != nil {
		return 0, err
	}
	if string(header) != walMagic {
		return 0, fmt.Errorf("wal: bad header")
	}
	r.Discard(walHeader)
	off := int64(walHeader)
	count := 0
	for size-off >= 2 {
		prefix, err := r.Peek(2)
		if err != nil {
			return 0, err
		}
		n := int(binary.LittleEndian.Uint16(prefix))
		length := 2 + n + 16
		if n == 0 || n > walMaxIDLen || int64(length) > size-off {
			break
		}
		record, err := r.Peek(length)
		if err != nil {
			return 0, err
		}
		// Startup is single-threaded and s.wal is still nil. Reuse the stable
		// string already owned by the series instead of retaining the read buffer.
		name := record[2 : 2+n]
		var id string
		if sr := s.series[string(name)]; sr != nil {
			id = sr.id
		} else {
			id = string(name)
		}
		ts := int64(binary.LittleEndian.Uint64(record[2+n:]))
		value := math.Float64frombits(binary.LittleEndian.Uint64(record[10+n:]))
		s.Append(id, ts, value)
		r.Discard(length)
		off += int64(length)
		count++
	}
	if count > 0 {
		// Even if a checkpoint already covered the entire log, the next flush
		// must reclaim it. A crash can happen between publishing and truncating.
		s.revision.Add(1)
		s.log.Info("tsdb: wal replayed", "records", count)
	}
	return off, nil
}

func (w *walLog) append(id string, ts int64, v float64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.appendLocked(id, ts, v)
}

func (w *walLog) appendLocked(id string, ts int64, v float64) error {
	if len(id) == 0 || len(id) > walMaxIDLen {
		return fmt.Errorf("wal: bad series id")
	}
	if w.f == nil {
		if err := w.reopen(); err != nil {
			return err
		}
	}
	if w.bw.Available() < 2+len(id)+16 {
		if err := w.bw.Flush(); err != nil {
			return err
		}
	}
	record := binary.LittleEndian.AppendUint16(w.bw.AvailableBuffer(), uint16(len(id)))
	record = append(record, id...)
	record = binary.LittleEndian.AppendUint64(record, uint64(ts))
	record = binary.LittleEndian.AppendUint64(record, math.Float64bits(v))
	w.dirty = true
	_, err := w.bw.Write(record)
	return err
}

func (w *walLog) sync() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.syncLocked()
}

func (w *walLog) syncLocked() error {
	if w.f == nil {
		if err := w.reopen(); err != nil {
			return err
		}
	}
	if !w.dirty {
		return nil
	}
	if err := w.bw.Flush(); err != nil {
		return err
	}
	if err := w.f.Sync(); err != nil {
		return err
	}
	w.dirty = false
	return nil
}

func (w *walLog) size() (int64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.syncLocked(); err != nil {
		return 0, err
	}
	st, err := w.f.Stat()
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// off is captured on a record boundary before writing the checkpoint.
func (w *walLog) discardPrefix(off int64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.syncLocked(); err != nil {
		return err
	}
	st, err := w.f.Stat()
	if err != nil {
		return err
	}
	if off <= walHeader {
		return nil
	}
	if off > st.Size() {
		return fmt.Errorf("wal: checkpoint offset past end")
	}
	if off == st.Size() {
		// The common case: no writes arrived during the checkpoint. Keep the
		// existing valid header and writer buffer, with no replacement file.
		if err := w.f.Truncate(walHeader); err != nil {
			return err
		}
		if _, err := w.f.Seek(0, io.SeekEnd); err != nil {
			return err
		}
		w.dirty = true
		return w.syncLocked()
	}
	return w.keepTail(off, st.Size()-off)
}

// Concurrent writes are already durable in the old log. Stream them to a
// new file instead of allocating the entire tail and truncating it in place.
// Both the old and new file are valid against the published checkpoint.
func (w *walLog) keepTail(off, n int64) error {
	tmp := w.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if _, err = f.WriteString(walMagic); err == nil {
		_, err = io.CopyN(f, io.NewSectionReader(w.f, off, n), n)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// Windows requires both handles closed for replacement. Reopen whichever
	// complete file survived, including on a failed rename.
	if err = w.f.Close(); err == nil {
		err = os.Rename(tmp, w.path)
	}
	w.f = nil
	if e := w.reopen(); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	return syncBlockDir(filepath.Dir(w.path))
}

func (w *walLog) reopen() error {
	if w.bw == nil {
		return os.ErrClosed
	}
	f, err := os.OpenFile(w.path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if _, err = f.Seek(0, io.SeekEnd); err != nil {
		f.Close()
		return err
	}
	w.f = f
	w.bw.Reset(f)
	return nil
}

func (w *walLog) close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	defer func() { w.bw = nil }()
	if w.f == nil {
		return nil
	}
	err := w.syncLocked()
	if closeErr := w.f.Close(); err == nil {
		err = closeErr
	}
	w.f = nil
	return err
}

func (s *Store) walWrite(id string, ts int64, v float64) {
	if s.wal == nil {
		return
	}
	if err := s.wal.append(id, ts, v); err != nil {
		s.log.Warn("tsdb: wal append failed", "series", id, "err", err)
	}
}

func (s *Store) walSync() error {
	if s.wal == nil {
		return nil
	}
	return s.wal.sync()
}

func (s *Store) walSyncSize() (int64, error) {
	if s.wal == nil {
		return 0, nil
	}
	return s.wal.size()
}

func (s *Store) walDiscard(off int64) error {
	if s.wal == nil {
		return nil
	}
	return s.wal.discardPrefix(off)
}
