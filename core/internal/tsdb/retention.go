package tsdb

import (
	"container/heap"
	"os"
	"sort"
	"time"
)

// Keep failed unlinks in the index so they still count towards the size
// budget and the next pass retries them. Never compensate by removing a
// newer block outside the selected prefix. Caller holds the series lock.
func dropBlocks(dir string, blocks *[]blockMeta, bytes *int64, n int) bool {
	b := *blocks
	removed := 0
	for _, m := range b[:n] {
		if err := os.Remove(blockFile(dir, m.start)); err != nil && !os.IsNotExist(err) {
			break
		}
		removed++
		*bytes -= m.size
	}
	if removed == 0 {
		return false
	}
	*blocks = compactTail(b, removed)
	return true
}

func (s *Store) enforceRetention() {
	now := time.Now()
	if s.opt.Retention > 0 || s.opt.RetentionSize > 0 {
		s.retainRaw(now)
	}
	for _, t := range s.tiers {
		if t.enforceRetention(now) {
			s.revision.Add(1)
		}
	}
}

func (s *Store) retainRaw(now time.Time) {
	s.checkpointMu.Lock()
	defer s.checkpointMu.Unlock()
	var cutoff int64
	if s.opt.Retention > 0 {
		cutoff = now.Add(-s.opt.Retention).Unix()
	}
	s.mu.RLock()
	all := make([]*series, 0, len(s.series))
	for _, sr := range s.series {
		all = append(all, sr)
	}
	s.mu.RUnlock()

	limit := s.opt.RetentionSize
	var total int64
	for _, sr := range all {
		sr.mu.Lock()
		if cutoff > 0 {
			n := sort.Search(len(sr.ts), func(i int) bool { return sr.ts[i] >= cutoff })
			if n > 0 {
				sr.ts = compactTail(sr.ts, n)
				sr.vals = compactTail(sr.vals, n)
				s.revision.Add(1)
			}
			if len(sr.blocks) > 0 && sr.blocks[0].end < cutoff {
				n = sort.Search(len(sr.blocks), func(i int) bool { return sr.blocks[i].end >= cutoff })
				if dropBlocks(s.seriesDir(sr.id), &sr.blocks, &sr.archivedBytes, n) {
					s.revision.Add(1)
				}
			}
		}
		total += sr.archivedBytes
		sr.mu.Unlock()
	}
	if limit > 0 && total > limit {
		s.trimRaw(all, limit)
	}
}

// One cursor per series, only when over budget. No references per archived
// block or global sort. A flush already in progress may append a new block,
// but cannot mutate an existing prefix while checkpointMu excludes retention.
type blockCursor struct {
	sr     *series
	blocks []blockMeta
	n      int
}
type oldestBlocks []blockCursor

func (h oldestBlocks) Len() int { return len(h) }
func (h oldestBlocks) Less(i, j int) bool {
	a, b := h[i], h[j]
	x, y := a.blocks[a.n].start, b.blocks[b.n].start
	if x == y {
		return a.sr.id < b.sr.id
	}
	return x < y
}
func (h oldestBlocks) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *oldestBlocks) Push(x any)   { *h = append(*h, x.(blockCursor)) }
func (h *oldestBlocks) Pop() any {
	n := len(*h) - 1
	last := (*h)[n]
	*h = (*h)[:n]
	return last
}

func (s *Store) trimRaw(all []*series, limit int64) {
	cursors := make(oldestBlocks, 0, len(all))
	var total int64
	for _, sr := range all {
		sr.mu.Lock()
		if len(sr.blocks) > 0 {
			cursors = append(cursors, blockCursor{sr: sr, blocks: sr.blocks})
			total += sr.archivedBytes
		}
		sr.mu.Unlock()
	}
	// heap.Pop leaves exhausted cursors in the backing array. Keep them
	// there to apply each selected series prefix in one operation.
	q := cursors
	heap.Init(&q)
	for total > limit && len(q) > 0 {
		head := &q[0]
		total -= head.blocks[head.n].size
		head.n++
		if head.n == len(head.blocks) {
			heap.Pop(&q)
		} else {
			heap.Fix(&q, 0)
		}
	}
	for _, c := range cursors {
		if c.n == 0 {
			continue
		}
		c.sr.mu.Lock()
		if dropBlocks(s.seriesDir(c.sr.id), &c.sr.blocks, &c.sr.archivedBytes, c.n) {
			s.revision.Add(1)
		}
		c.sr.mu.Unlock()
	}
}
