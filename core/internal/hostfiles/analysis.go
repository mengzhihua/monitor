package hostfiles

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Keep the response well inside the file relay's frame limit, even for very
// long, JSON-escaped paths. A report is never written to the managed tree.
const (
	analysisEntries = 100_000
	analysisDepth   = 64
	analysisPath    = 2048
	analysisTop     = 20
)

type fileTotals struct {
	Count int   `json:"count"`
	Size  int64 `json:"size"`
}

// Retained storage is reported only as aggregate bytes, including metadata.
// It never contributes file names or entries to the rankings.
type retainedBytes struct {
	Trash    int64 `json:"trash"`
	Versions int64 `json:"versions"`
	Backups  int64 `json:"backups"`
}

type folderTotal struct {
	Name string `json:"name"`
	fileTotals
}

type fileSample struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Kind     string `json:"kind"`
}

// FileReport describes regular files by logical size. Files is the union of
// the largest, most recently modified and least recently modified entries.
type FileReport struct {
	At          int64                 `json:"at"`
	Visited     int                   `json:"visited"`
	Skipped     int                   `json:"skipped"`
	Limit       string                `json:"limit,omitempty"`
	Total       fileTotals            `json:"total"`
	Direct      fileTotals            `json:"direct"`
	Kinds       map[string]fileTotals `json:"kinds"`
	FolderCount int                   `json:"folder_count"`
	Folders     []folderTotal         `json:"folders"`
	Top         int                   `json:"top"`
	Files       []fileSample          `json:"files"`
	Volume      *Usage                `json:"root_volume,omitempty"`
	Duplicates  *DuplicateReport      `json:"duplicates,omitempty"`
	Retained    *retainedBytes        `json:"retained,omitempty"`
}

var analysisTypes = map[string]string{
	"image":    "jpg jpeg jpe png gif heic heif webp avif bmp svg tiff tif raw dng ico",
	"video":    "mp4 mov mkv webm avi mpg mpeg m4v ts m2ts wmv flv 3gp",
	"audio":    "mp3 wav m4a aac flac ogg opus wma aiff alac",
	"document": "doc docx xls xlsx ppt pptx pdf txt md csv rtf epub mobi odt ods pages numbers",
	"archive":  "zip 7z tar gz xz bz2 tgz rar zst iso dmg",
	"other":    "",
}

var extensionGroups = func() map[string]string {
	groups := make(map[string]string)
	for group, extensions := range analysisTypes {
		for ext := range strings.FieldsSeq(extensions) {
			groups["."+ext] = group
		}
	}
	return groups
}()

func fileGroup(name string) string {
	if group := extensionGroups[strings.ToLower(path.Ext(name))]; group != "" {
		return group
	}
	return "other"
}

type analysisFilter struct {
	name, group, suffix        string
	small, large, since, until int64
}

func parseAnalysisFilter(args map[string]string) (analysisFilter, error) {
	f := analysisFilter{name: strings.ToLower(strings.TrimSpace(args["query"])), group: args["kind"],
		suffix: strings.TrimPrefix(strings.ToLower(strings.TrimSpace(args["extension"])), "."), large: math.MaxInt64, since: math.MinInt64, until: math.MaxInt64}
	if _, ok := analysisTypes[f.group]; !ok && f.group != "" {
		return f, errors.New("文件类型无效")
	}
	if len(f.name) > 255 || len(f.suffix) > 64 || strings.ContainsAny(f.suffix, "/\\") || strings.HasPrefix(f.suffix, ".") || strings.TrimSpace(args["extension"]) == "." {
		return f, errors.New("文件名或扩展名条件无效")
	}
	for key, field := range map[string]*int64{"min_size": &f.small, "max_size": &f.large, "since": &f.since, "until": &f.until} {
		if v := args[key]; v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return f, errors.New("文件大小或时间条件无效")
			}
			*field = n
		}
	}
	if f.small < 0 || f.large < f.small || f.until <= f.since {
		return f, errors.New("请检查文件大小和修改时间范围")
	}
	return f, nil
}

func (f analysisFilter) match(name string, size, modified int64) bool {
	if size < f.small || size > f.large || modified < f.since || modified >= f.until {
		return false
	}
	if f.name == "" && f.suffix == "" {
		return true
	}
	lower := strings.ToLower(name)
	return strings.Contains(lower, f.name) && (f.suffix == "" || strings.HasSuffix(lower, "."+f.suffix))
}

func (s *Store) analyze(parent context.Context, args map[string]string) (json.RawMessage, error) {
	dir := args["path"]
	if dir == "" {
		dir = "."
	}
	if !valid(dir) || len(dir) > analysisPath || strings.Count(dir, "/") >= analysisDepth {
		return nil, errors.New("无效的分析目录")
	}
	if mode := args["duplicates"]; mode != "" && mode != "1" {
		return nil, errors.New("无效的查重选项")
	}
	filter, err := parseAnalysisFilter(args)
	if err != nil {
		return nil, err
	}
	// Only claim the analysis slot under the operation lock. A report is a
	// best-effort view of a live tree, and must not stall uploads or listings.
	if !s.mu.TryLock() {
		return nil, errors.New("文件操作进行中，请重试")
	}
	if s.closed || s.Dir == "" {
		s.mu.Unlock()
		return nil, errors.New("此主机的文件服务不可用")
	}
	s.scanMu.Lock()
	if s.stopAnalysis != nil {
		s.scanMu.Unlock()
		s.mu.Unlock()
		return nil, errors.New("此主机正在分析，请稍后重试")
	}
	ctx, stop := context.WithTimeout(parent, 8*time.Second)
	s.stopAnalysis = stop
	s.scanMu.Unlock()
	s.mu.Unlock()
	defer func() {
		stop()
		// Cleanup must not wait for a long upload or archive operation.
		s.scanMu.Lock()
		s.stopAnalysis = nil
		s.scanMu.Unlock()
	}()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a := newAnalysis(filter)
	if args["duplicates"] == "1" {
		a.Duplicates = &DuplicateReport{Groups: []duplicateGroup{}}
	}
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		if s.Create && dir == "." && errors.Is(err, os.ErrNotExist) {
			return a.result()
		}
		return nil, errors.New("无法读取文件根目录")
	}
	defer root.Close()
	target := root
	if dir != "." {
		for part := range strings.SplitSeq(dir, "/") {
			info, err := target.Lstat(part)
			if err != nil || !info.IsDir() {
				return nil, errors.New("分析目录不存在或不可用")
			}
			next, err := openAnalysisDir(target, info)
			if err != nil {
				return nil, errors.New("无法打开分析目录")
			}
			defer next.Close()
			target = next
		}
	}
	if free, total, err := diskUsage(s.Dir); err == nil && total > 0 && free <= total {
		a.Volume = &Usage{Free: free, Total: total}
	}
	if err := a.walk(ctx, target, dir, 0, nil); err != nil {
		return nil, errors.New("分析目录读取失败")
	}
	if a.Duplicates != nil {
		a.Duplicates.verify(ctx, root, a.candidates)
	}
	if dir == "." && args["retained"] == "1" && a.Limit == "" {
		a.retainedUsage(ctx, root)
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil, errors.New("文件服务已关闭")
	}
	return a.result()
}

// Anchor each descent to the opened directory. A concurrently replaced
// entry must not redirect a scan into another tree or a private slot.
func openAnalysisDir(parent *os.Root, info os.FileInfo) (*os.Root, error) {
	child, err := parent.OpenRoot(info.Name())
	if err != nil {
		return nil, err
	}
	if st, err := child.Stat("."); err != nil || !os.SameFile(info, st) {
		child.Close()
		return nil, errors.New("目录已变化")
	}
	return child, nil
}

type analysis struct {
	FileReport
	filter                  analysisFilter
	largest, newest, oldest []fileSample
	budget                  int
	candidates              []duplicateCandidate
}

func newAnalysis(filter analysisFilter) *analysis {
	return &analysis{filter: filter, budget: analysisEntries, FileReport: FileReport{Top: analysisTop, Kinds: map[string]fileTotals{}, Folders: []folderTotal{}, Files: []fileSample{}}}
}

// Ordinary files get the full scan budget first. Do not report misleading
// zeroes for private storage that was unreadable or cut short.
func (a *analysis) retainedUsage(ctx context.Context, root *os.Root) {
	var held retainedBytes
	before := a.Skipped
	for _, slot := range []struct {
		name  string
		total *int64
	}{{trashName, &held.Trash}, {versionName, &held.Versions}, {backupName, &held.Backups}} {
		info, err := root.Lstat(slot.name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			a.Skipped++
			continue
		}
		child, err := openAnalysisDir(root, info)
		if err != nil {
			a.Skipped++
			continue
		}
		err = a.walk(ctx, child, slot.name, 1, slot.total)
		child.Close()
		if err != nil {
			a.Skipped++
		}
		if a.Limit != "" {
			return
		}
	}
	if a.Skipped == before {
		a.Retained = &held
	}
}

func (a *analysis) walk(ctx context.Context, root *os.Root, dir string, depth int, held *int64) error {
	for e, err := range directoryEntries(root, ".") {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			a.Limit = "time"
			return nil
		}
		if a.Visited >= a.budget {
			a.Limit = "entries"
			return nil
		}
		a.Visited++
		name := e.Name()
		if held == nil && reservedName(strings.ToLower(name)) {
			continue
		}
		rel := joinSlash(dir, name)
		if len(rel) > analysisPath || !valid(name) || e.Type()&os.ModeSymlink != 0 {
			a.Skipped++
			continue
		}
		info, err := e.Info()
		if err != nil {
			a.Skipped++
			continue
		}
		switch {
		case info.IsDir():
			if depth >= analysisDepth {
				a.Skipped++
				continue
			}
			child, err := openAnalysisDir(root, info)
			if err != nil {
				a.Skipped++
				continue
			}
			before := a.Total
			err = a.walk(ctx, child, rel, depth+1, held)
			child.Close()
			if err != nil {
				a.Skipped++
			}
			if depth == 0 && a.Total.Count > before.Count {
				a.FolderCount++
				folder := folderTotal{name, fileTotals{a.Total.Count - before.Count, a.Total.Size - before.Size}}
				a.Folders = topEntries(a.Folders, folder, func(x, y folderTotal) int {
					return cmp.Or(cmp.Compare(y.Size, x.Size), strings.Compare(x.Name, y.Name))
				})
			}
			if a.Limit != "" {
				return nil
			}
		case info.Mode().IsRegular():
			if held == nil {
				a.addFile(rel, info, depth == 0)
			} else if info.Size() < 0 || *held > math.MaxInt64-info.Size() {
				a.Skipped++
			} else {
				*held += info.Size()
			}
		default:
			a.Skipped++
		}
	}
	return nil
}

func (a *analysis) addFile(rel string, info os.FileInfo, direct bool) {
	size, modified := info.Size(), info.ModTime().Unix()
	if !a.filter.match(info.Name(), size, modified) {
		return
	}
	kind := fileGroup(info.Name())
	if a.filter.group != "" && a.filter.group != kind {
		return
	}
	if size < 0 || a.Total.Size > math.MaxInt64-size {
		a.Skipped++
		return
	}
	a.Total.Count++
	a.Total.Size += size
	if direct {
		a.Direct.Count++
		a.Direct.Size += size
	}
	bucket := a.Kinds[kind]
	bucket.Count++
	bucket.Size += size
	a.Kinds[kind] = bucket
	f := fileSample{rel, size, modified, kind}
	if a.Duplicates != nil && size > 0 {
		if len(a.candidates) < duplicateCandidates {
			a.candidates = append(a.candidates, duplicateCandidate{f, info})
		} else {
			a.Duplicates.Overflow++
		}
	}
	a.largest = topEntries(a.largest, f, func(x, y fileSample) int { return cmp.Or(cmp.Compare(y.Size, x.Size), strings.Compare(x.Path, y.Path)) })
	a.newest = topEntries(a.newest, f, func(x, y fileSample) int {
		return cmp.Or(cmp.Compare(y.Modified, x.Modified), strings.Compare(x.Path, y.Path))
	})
	a.oldest = topEntries(a.oldest, f, func(x, y fileSample) int {
		return cmp.Or(cmp.Compare(x.Modified, y.Modified), strings.Compare(x.Path, y.Path))
	})
}

func topEntries[T any](rows []T, item T, compare func(T, T) int) []T {
	if len(rows) == analysisTop && compare(rows[analysisTop-1], item) <= 0 {
		return rows
	}
	i, _ := slices.BinarySearchFunc(rows, item, compare)
	if len(rows) == analysisTop {
		rows = rows[:analysisTop-1]
	}
	return slices.Insert(rows, i, item)
}

func (a *analysis) result() (json.RawMessage, error) {
	seen := map[string]bool{}
	for _, list := range [][]fileSample{a.largest, a.newest, a.oldest} {
		for _, file := range list {
			if !seen[file.Path] {
				seen[file.Path] = true
				a.Files = append(a.Files, file)
			}
		}
	}
	a.At = time.Now().Unix()
	return json.Marshal(a.FileReport)
}
