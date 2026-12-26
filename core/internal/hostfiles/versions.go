package hostfiles

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	versionName     = ".monitor-versions"
	maxVersionsEach = 20
)

type FileVersion struct {
	createdNS int64
	ID        string `json:"id"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Created   int64  `json:"created"`
	Mode      string `json:"mode,omitempty"`
}

type versionMeta struct {
	CreatedNS int64  `json:"created_ns,omitempty"`
	ID        string `json:"id"`
	Path      string `json:"path"`
	Created   int64  `json:"created"`
	Mode      string `json:"mode,omitempty"`
}

func (s *Store) chmod(root *os.Root, path, mode string) error {
	perm, err := parseFileMode(mode)
	if err != nil {
		return err
	}
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("不支持符号链接")
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return errors.New("仅支持普通文件和目录")
	}
	return root.Chmod(path, perm)
}

func parseFileMode(raw string) (os.FileMode, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, errors.New("无效权限")
	}
	value, err := strconv.ParseUint(raw, 8, 12)
	if err != nil || value > 0o777 {
		return 0, errors.New("权限必须是 000 到 777 的八进制")
	}
	return os.FileMode(value), nil
}

// Compare before retaining a version. For chunk uploads neither the existing
// file nor the staged one needs to fit in memory.
func sameContents(dir *os.Root, name string, before os.FileInfo, incoming io.Reader, size int64) (bool, error) {
	if before.Size() != size {
		return false, nil
	}
	f, err := dir.Open(name)
	if err != nil {
		return false, err
	}
	defer f.Close()
	n := min(size, 32<<10)
	left, right := make([]byte, n), make([]byte, n)
	for remaining := size; remaining > 0; remaining -= n {
		n := min(n, remaining)
		if _, err = io.ReadFull(f, left[:n]); err != nil {
			return false, err
		}
		if _, err = io.ReadFull(incoming, right[:n]); err != nil {
			return false, err
		}
		if !bytes.Equal(left[:n], right[:n]) {
			return false, nil
		}
	}
	return true, checkCurrent(dir, name, before)
}

func checkCurrent(dir *os.Root, name string, before os.FileInfo) error {
	st, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	if !os.SameFile(st, before) || st.Size() != before.Size() || st.Mode() != before.Mode() || !st.ModTime().Equal(before.ModTime()) {
		return errors.New("文件已变化，请刷新后重试")
	}
	return nil
}

// replaceFile also handles restores. Compare with the source before creating a
// staging file, then publish in the destination directory after the snapshot.
func (s *Store) replaceFile(root *os.Root, path string, data []byte, version, mode string) error {
	var src io.ReadSeeker = bytes.NewReader(data)
	size := int64(len(data))
	var file *os.File
	if version != "" {
		st, err := root.Lstat(version)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Size() > maxTransfer {
			return errors.New("版本内容无效")
		}
		file, err = root.Open(version)
		if err != nil {
			return err
		}
		defer file.Close()
		src, size = file, st.Size()
	}
	target := filepath.FromSlash(path)
	dir, err := root.OpenRoot(filepath.Dir(target))
	if err != nil {
		return err
	}
	defer dir.Close()
	name := filepath.Base(target)
	info, err := dir.Lstat(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info != nil {
		if !info.Mode().IsRegular() {
			return errors.New("只能覆盖普通文件")
		}
		if mode == "" || mode == formatMode(info.Mode()) {
			same, e := sameContents(dir, name, info, src, size)
			if e != nil || same {
				return e
			}
			if _, e = src.Seek(0, io.SeekStart); e != nil {
				return e
			}
		}
	}
	temp := stagePrefix + rand.Text()
	if info == nil {
		temp = name
	}
	if err = writeCopy(dir, temp, src, size, mode); err != nil || info == nil {
		return err
	}
	defer dir.Remove(temp)
	// On Windows an open version cannot be pruned, even after its bytes
	// have already been copied to staging.
	if file != nil {
		if err = file.Close(); err != nil {
			return err
		}
	}
	return s.publishReplacement(root, dir, path, temp, info)
}

// Only prune after a successful rename. In particular, the selected version
// can be the oldest at the retention limit and must survive a failed restore.
func (s *Store) publishReplacement(root, dir *os.Root, path, temp string, info os.FileInfo) error {
	name := filepath.Base(filepath.FromSlash(path))
	if err := checkCurrent(root, filepath.FromSlash(path), info); err != nil {
		return err
	}
	items, err := versionsFor(root, path)
	if err != nil {
		return err
	}
	slot, err := snapshotVersion(root, path, info)
	if err != nil {
		return err
	}
	if err = checkCurrent(dir, name, info); err == nil {
		err = dir.Rename(temp, name)
	}
	if err != nil {
		_ = removeTree(root, slot)
		return err
	}
	for _, item := range items[min(len(items), maxVersionsEach-1):] {
		if err = removeTree(root, filepath.Join(versionName, item.ID)); err != nil {
			return errors.New("文件已保存，清理过期版本失败")
		}
	}
	return nil
}

// The prefix is only a lookup hint. Validate the exact path and slot ID in
// metadata before listing or pruning. Legacy random IDs have no prefix.
func versionPrefix(path string) string {
	key := sha256.Sum256([]byte(path))
	return hex.EncodeToString(key[:8]) + "-"
}

func snapshotVersion(root *os.Root, path string, info os.FileInfo) (string, error) {
	if info.Size() > maxTransfer {
		return "", errors.New("文件超过版本保留上限")
	}
	if err := root.Mkdir(versionName, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	id := versionPrefix(path) + rand.Text()
	now := time.Now()
	raw, err := json.Marshal(versionMeta{ID: id, Path: path, Created: now.Unix(), CreatedNS: now.UnixNano(), Mode: formatMode(info.Mode())})
	if err != nil {
		return "", err
	}
	if len(raw) > 4096 {
		return "", errors.New("版本记录的路径过长")
	}
	f, err := root.Open(filepath.FromSlash(path))
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(st, info) {
		return "", errors.New("文件已变化，请刷新后重试")
	}
	slot := filepath.Join(versionName, id)
	if err = root.Mkdir(slot, 0700); err != nil {
		return "", err
	}
	if err = writeCopy(root, filepath.Join(slot, "content"), f, info.Size(), ""); err == nil {
		err = writeFile(root, filepath.Join(slot, "meta.json"), raw)
	}
	if err != nil {
		_ = removeTree(root, slot)
		return "", err
	}
	return slot, nil
}

func (s *Store) listVersions(root *os.Root, path string) (json.RawMessage, error) {
	items, err := versionsFor(root, path)
	if err != nil {
		return nil, err
	}
	return json.Marshal(items)
}

func versionsFor(root *os.Root, path string) ([]FileVersion, error) {
	if path == "." || !valid(path) {
		return nil, errors.New("请选择文件")
	}
	items := make([]FileVersion, 0)
	prefix := versionPrefix(path)
	err := walkSlots(root, versionName, func(id string) {
		if strings.Contains(id, "-") && !strings.HasPrefix(id, prefix) {
			return
		}
		meta, slot, e := versionSlot(root, id)
		if e != nil || meta.Path != path {
			return
		}
		st, e := root.Lstat(filepath.Join(slot, "content"))
		if e != nil || !st.Mode().IsRegular() {
			return
		}
		items = append(items, FileVersion{ID: id, Path: path, Size: st.Size(), Created: meta.Created, Mode: meta.Mode, createdNS: meta.CreatedNS})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Created != b.Created {
			return a.Created > b.Created
		}
		if a.createdNS != b.createdNS {
			return a.createdNS > b.createdNS
		}
		return a.ID > b.ID
	})
	return items, nil
}

func (s *Store) restoreVersion(root *os.Root, id string) (json.RawMessage, error) {
	meta, slot, err := versionSlot(root, id)
	if err != nil {
		return nil, err
	}
	if !valid(meta.Path) || meta.Path == "." {
		return nil, errors.New("版本记录的路径无效")
	}
	if parent := filepath.Dir(filepath.FromSlash(meta.Path)); parent != "." {
		if err = root.MkdirAll(parent, 0750); err != nil {
			return nil, err
		}
	}
	if err = s.replaceFile(root, meta.Path, nil, filepath.Join(slot, "content"), meta.Mode); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]string{"path": meta.Path})
}

func versionSlot(root *os.Root, id string) (versionMeta, string, error) {
	if id == "." || strings.ContainsAny(id, "/\\:") || !filepath.IsLocal(id) {
		return versionMeta{}, "", errors.New("无效版本")
	}
	slot := filepath.Join(versionName, id)
	st, err := root.Lstat(slot)
	if err != nil || !st.IsDir() {
		return versionMeta{}, "", errors.New("版本目录无效")
	}
	raw, err := readFile(root, filepath.Join(slot, "meta.json"))
	if err != nil {
		return versionMeta{}, "", err
	}
	var meta versionMeta
	if err = json.Unmarshal(raw, &meta); err != nil || meta.ID != id || meta.Path == "" {
		return versionMeta{}, "", errors.New("版本记录损坏")
	}
	return meta, slot, nil
}

func formatMode(mode os.FileMode) string {
	return strconv.FormatUint(uint64(mode.Perm()), 8)
}
