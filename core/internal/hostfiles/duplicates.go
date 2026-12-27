package hostfiles

import (
	"cmp"
	"context"
	"crypto/sha256"
	"io"
	"os"
	"slices"
	"strings"
)

const (
	duplicateCandidates = 10_000
	duplicateReadBudget = 256 << 20
	duplicateExamples   = 5
)

type duplicateCandidate struct {
	fileSample
	info os.FileInfo
}
type duplicateGroup struct {
	Count int          `json:"count"`
	Extra int64        `json:"extra"`
	Files []fileSample `json:"files"`
}

// DuplicateReport contains no digests or contents. Extra counts logical bytes
// beyond one file per group, not an estimate of physical space reclaimed.
type DuplicateReport struct {
	Checked    int              `json:"checked"`
	Links      int              `json:"links"`
	Overflow   int              `json:"overflow"`
	Unreadable int              `json:"unreadable"`
	OverBudget int              `json:"over_budget"`
	TimedOut   int              `json:"timed_out"`
	Count      int              `json:"count"`
	Extra      int64            `json:"extra"`
	Groups     []duplicateGroup `json:"groups"`
}

type duplicateKey struct {
	size   int64
	digest [sha256.Size]byte
}

func (d *DuplicateReport) verify(ctx context.Context, root *os.Root, files []duplicateCandidate) {
	slices.SortFunc(files, func(a, b duplicateCandidate) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), strings.Compare(a.Path, b.Path))
	})
	seen := map[string]bool{}
	groups := map[duplicateKey]*duplicateGroup{}
	remaining := int64(duplicateReadBudget)
	buf := make([]byte, 64<<10)
	for len(files) > 0 {
		n := 1
		for n < len(files) && files[n].Size == files[0].Size {
			n++
		}
		batch := files[:n]
		files = files[n:]
		if n < 2 {
			continue
		}
		// Leave room for smaller groups when even one pair cannot fit.
		if batch[0].Size > remaining/2 {
			d.OverBudget += n
			continue
		}
		for _, f := range batch {
			if ctx.Err() != nil {
				d.TimedOut++
				continue
			}
			if f.Size > remaining {
				d.OverBudget++
				continue
			}
			key, status := fingerprint(ctx, root, f, seen, buf, &remaining)
			switch status {
			case linked:
				d.Links++
				continue
			case unavailable:
				d.Unreadable++
				continue
			case interrupted:
				d.TimedOut++
				continue
			}
			d.Checked++
			g := groups[key]
			if g == nil {
				g = &duplicateGroup{}
				groups[key] = g
			}
			g.Count++
			if g.Count > 1 {
				g.Extra += f.Size
			}
			if len(g.Files) < duplicateExamples {
				g.Files = append(g.Files, f.fileSample)
			}
		}
	}
	for _, g := range groups {
		if g.Count < 2 {
			continue
		}
		d.Count++
		d.Extra += g.Extra
		d.Groups = topEntries(d.Groups, *g, func(a, b duplicateGroup) int {
			return cmp.Or(cmp.Compare(b.Extra, a.Extra), strings.Compare(a.Files[0].Path, b.Files[0].Path))
		})
	}
}

type fingerprintStatus int

const (
	unavailable fingerprintStatus = iota
	linked
	interrupted
	verified
)

// Only read a handle matching the file inspected in the metadata pass.
// Recheck both the handle and the directory entry after the bounded read.
func fingerprint(ctx context.Context, root *os.Root, c duplicateCandidate, seen map[string]bool, buf []byte, remaining *int64) (key duplicateKey, status fingerprintStatus) {
	matches := func(info os.FileInfo, err error) bool {
		return err == nil && info.Mode().IsRegular() && info.Size() == c.Size && info.ModTime().Equal(c.info.ModTime()) && os.SameFile(c.info, info)
	}
	if !matches(root.Lstat(c.Path)) {
		return
	}
	f, err := root.OpenFile(c.Path, os.O_RDONLY|duplicateOpenFlags, 0)
	if err != nil {
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if !matches(st, err) {
		return
	}
	id, err := downloadFileID(f, st)
	if err != nil || id == "" {
		return
	}
	if seen[id] {
		return key, linked
	}
	h := sha256.New()
	for left := c.Size; left > 0; {
		if ctx.Err() != nil {
			return key, interrupted
		}
		n, err := io.ReadFull(f, buf[:min(int64(len(buf)), left)])
		*remaining -= int64(n)
		if err != nil {
			return
		}
		h.Write(buf[:n])
		left -= int64(n)
	}
	if !matches(f.Stat()) || !matches(root.Lstat(c.Path)) {
		return
	}
	seen[id] = true
	key.size = c.Size
	h.Sum(key.digest[:0])
	return key, verified
}
