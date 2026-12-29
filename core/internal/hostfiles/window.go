package hostfiles

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	listLimit  = 4096 // existing list clients expect an array or an explicit error
	windowSize = 1000
)

type directoryWindow struct {
	Items   []Entry `json:"items"`
	Batch   int     `json:"batch"`
	Batches int     `json:"batches"`
	Count   int     `json:"count"`
	Skipped int     `json:"skipped"`
	Partial bool    `json:"partial,omitempty"`
}

// The client explicitly opts in to windows. Collect only names for ordering,
// then stat a single batch. No open directory or cursor survives the request.
func listWindow(ctx context.Context, root *os.Root, path string, dir *os.File, initial []os.DirEntry, args map[string]string) (json.RawMessage, error) {
	batch := 1
	if raw := args["batch"]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return nil, errors.New("无效的目录批次")
		}
		batch = n
	}
	focus := args["focus"]
	if focus != "" && (!valid(focus) || focus == "." || strings.Contains(focus, "/") || reservedName(strings.ToLower(focus))) {
		return nil, errors.New("无效的定位文件名")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	result := directoryWindow{Items: []Entry{}}
	names := make([]string, 0, len(initial))
	entries := initial
	visited := 0
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for _, item := range entries {
			if visited >= analysisEntries {
				result.Partial = true
				break
			}
			visited++
			name := item.Name()
			if reservedName(strings.ToLower(name)) {
				continue
			}
			if !valid(name) {
				result.Skipped++
				continue
			}
			names = append(names, name)
		}
		if result.Partial {
			break
		}
		var err error
		entries, err = dir.ReadDir(512)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(names)
	result.Count = len(names)
	result.Batches = max(1, (len(names)+windowSize-1)/windowSize)
	result.Batch = min(batch, result.Batches)
	if focus != "" {
		if index, found := slices.BinarySearch(names, focus); found {
			result.Batch = index/windowSize + 1
		} else if result.Partial {
			return nil, errors.New("目录超过 10 万项，当前批次范围中未找到目标，请缩小管理目录")
		}
	}
	start := (result.Batch - 1) * windowSize
	for _, name := range names[start:min(start+windowSize, len(names))] {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		info, err := root.Lstat(filepath.Join(path, name))
		if err != nil {
			result.Skipped++
			continue
		}
		result.Items = append(result.Items, entryFrom(info))
	}
	return json.Marshal(result)
}

// checkNames is an opt-in subset of list for copy conflict checks. Lstat
// respects the target filesystem's case rules and counts symlinks as occupied.
// No directory enumeration or file contents are needed, even in a large share.
func checkNames(ctx context.Context, root *os.Root, dir, encoded string) (json.RawMessage, error) {
	var names []string
	if len(encoded) > 128<<10 || json.Unmarshal([]byte(encoded), &names) != nil || len(names) == 0 || len(names) > 128 {
		return nil, errors.New("无效的待检查文件名列表")
	}
	found := make([]Entry, 0)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if name == "." || !valid(name) || strings.Contains(name, "/") {
			return nil, errors.New("无效的待检查文件名")
		}
		_, err := root.Lstat(filepath.Join(dir, name))
		switch {
		case err == nil:
			found = append(found, Entry{Name: name})
		case !errors.Is(err, os.ErrNotExist):
			return nil, err
		}
	}
	return json.Marshal(found)
}
