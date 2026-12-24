package hostfiles

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	trashName     = ".monitor-trash"
	maxSearchHits = 200
	maxSearchWalk = 20000
	maxStatWalk   = 20000
)

type SearchHit struct {
	Path string `json:"path"`
	Entry
}

type Usage struct {
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

type Stat struct {
	Entry
	Path  string `json:"path"`
	Files int    `json:"files,omitempty"`
}

type TrashItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Original string `json:"original"`
	Deleted  int64  `json:"deleted"`
}

type trashMeta struct {
	Name     string `json:"name"`
	Original string `json:"original"`
	Kind     string `json:"kind"`
	Deleted  int64  `json:"deleted"`
}

func entryFrom(info os.FileInfo) Entry {
	kind := "other"
	if info.IsDir() {
		kind = "folder"
	} else if info.Mode().IsRegular() {
		kind = "file"
	}
	return Entry{info.Name(), kind, info.Size(), info.ModTime().Unix(), fmt.Sprintf("%04o", info.Mode().Perm())}
}

func (s *Store) usage() (json.RawMessage, error) {
	free, total, err := diskUsage(s.Dir)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Usage{Free: free, Total: total})
}

func (s *Store) stat(root *os.Root, target string) (json.RawMessage, error) {
	info, err := root.Lstat(target)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("不支持符号链接")
	}
	out := Stat{Entry: entryFrom(info), Path: filepath.ToSlash(target)}
	if info.IsDir() {
		size, files, err := measureTree(root, target)
		if err != nil {
			return nil, err
		}
		out.Size = size
		out.Files = files
	}
	return json.Marshal(out)
}

func measureTree(root *os.Root, dir string) (int64, int, error) {
	var size int64
	var files int
	var walk func(string) error
	walk = func(current string) error {
		entries, err := readEntries(root, current)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if reservedName(entry.Name()) {
				continue
			}
			files++
			if files > maxStatWalk {
				return errors.New("目录项目过多，无法统计大小")
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			child := filepath.Join(current, entry.Name())
			if info.IsDir() {
				if err = walk(child); err != nil {
					return err
				}
				continue
			}
			if info.Mode().IsRegular() {
				size += info.Size()
			}
		}
		return nil
	}
	return size, files, walk(dir)
}

func (s *Store) search(root *os.Root, dir, query string) (json.RawMessage, error) {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 255 {
		return nil, errors.New("请输入搜索关键词")
	}
	needle := strings.ToLower(query)
	hits := make([]SearchHit, 0)
	visited := 0
	var walk func(string) error
	walk = func(current string) error {
		entries, err := readEntries(root, current)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if reservedName(entry.Name()) {
				continue
			}
			visited++
			if visited > maxSearchWalk {
				return errors.New("搜索范围过大，请进入更具体的目录")
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			rel := entry.Name()
			if current != "." {
				rel = filepath.ToSlash(filepath.Join(current, entry.Name()))
			}
			if strings.Contains(strings.ToLower(entry.Name()), needle) {
				hits = append(hits, SearchHit{Path: rel, Entry: entryFrom(info)})
				if len(hits) >= maxSearchHits {
					return io.EOF
				}
			}
			if info.IsDir() {
				if err = walk(filepath.FromSlash(rel)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(dir); err != nil && err != io.EOF {
		return nil, err
	}
	return json.Marshal(hits)
}

func (s *Store) trash(root *os.Root, target string) error {
	info, err := root.Lstat(target)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("不支持符号链接")
	}
	if err = root.Mkdir(trashName, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	id := rand.Text()
	slot := filepath.Join(trashName, id)
	if err = root.Mkdir(slot, 0700); err != nil {
		return err
	}
	name := filepath.Base(target)
	meta, err := json.Marshal(trashMeta{
		Name: name, Original: filepath.ToSlash(target), Kind: entryFrom(info).Kind, Deleted: time.Now().Unix(),
	})
	if err != nil {
		_ = root.Remove(slot)
		return err
	}
	if err = writeFile(root, filepath.Join(slot, "meta.json"), meta); err != nil {
		_ = removeTree(root, slot)
		return err
	}
	if err = root.Rename(target, filepath.Join(slot, name)); err != nil {
		_ = removeTree(root, slot)
		return err
	}
	return nil
}

func (s *Store) listTrash(root *os.Root) (json.RawMessage, error) {
	items := make([]TrashItem, 0)
	dir, err := root.Open(trashName)
	if errors.Is(err, os.ErrNotExist) {
		return json.Marshal(items)
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		item, err := readTrashItem(root, entry.Name())
		if err != nil {
			continue
		}
		items = append(items, item)
	}
	return json.Marshal(items)
}

func (s *Store) restoreTrash(root *os.Root, id string) error {
	item, payload, err := trashPayload(root, id)
	if err != nil {
		return err
	}
	original := item.Original
	if original == "" || original == "." || !valid(original) {
		return errors.New("回收站记录无效")
	}
	parent := path.Dir(original)
	if parent != "." {
		if err = mkdirAll(root, parent); err != nil {
			return err
		}
	}
	name := path.Base(original)
	if _, err = root.Lstat(filepath.FromSlash(original)); err == nil {
		name, err = availableName(root, parent, name)
		if err != nil {
			return err
		}
		original = joinSlash(parent, name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err = root.Rename(payload, filepath.FromSlash(original)); err != nil {
		return err
	}
	return removeTree(root, filepath.Join(trashName, id))
}

func (s *Store) purgeTrash(root *os.Root, id string) error {
	if _, _, err := trashPayload(root, id); err != nil {
		return err
	}
	return removeTree(root, filepath.Join(trashName, id))
}

func (s *Store) emptyTrash(root *os.Root) error {
	dir, err := root.Open(trashName)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err = removeTree(root, filepath.Join(trashName, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func trashPayload(root *os.Root, id string) (TrashItem, string, error) {
	if !validTrashID(id) {
		return TrashItem{}, "", errors.New("无效回收站项目")
	}
	item, err := readTrashItem(root, id)
	if err != nil {
		return TrashItem{}, "", err
	}
	return item, filepath.Join(trashName, id, item.Name), nil
}

func readTrashItem(root *os.Root, id string) (TrashItem, error) {
	if !validTrashID(id) {
		return TrashItem{}, errors.New("无效回收站项目")
	}
	raw, err := readFile(root, filepath.Join(trashName, id, "meta.json"))
	if err != nil {
		return TrashItem{}, err
	}
	var meta trashMeta
	if json.Unmarshal(raw, &meta) != nil || meta.Name == "" || strings.Contains(meta.Name, "/") {
		return TrashItem{}, errors.New("回收站记录无效")
	}
	info, err := root.Lstat(filepath.Join(trashName, id, meta.Name))
	if err != nil {
		return TrashItem{}, err
	}
	entry := entryFrom(info)
	return TrashItem{
		ID: id, Name: meta.Name, Kind: entry.Kind, Size: entry.Size, Modified: entry.Modified,
		Original: meta.Original, Deleted: meta.Deleted,
	}, nil
}

func validTrashID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func mkdirAll(root *os.Root, dir string) error {
	dir = path.Clean(dir)
	if dir == "." {
		return nil
	}
	if !valid(dir) {
		return errors.New("无效路径")
	}
	current := ""
	for _, part := range strings.Split(dir, "/") {
		current = joinSlash(current, part)
		err := root.Mkdir(filepath.FromSlash(current), 0750)
		if err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	return nil
}

func writeFile(root *os.Root, name string, data []byte) error {
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	return err
}

func readFile(root *os.Root, name string) ([]byte, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, 4096))
}
