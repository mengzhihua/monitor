package hostfiles

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	versionName     = ".monitor-versions"
	maxVersionsEach = 20
)

type FileVersion struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Created int64  `json:"created"`
	Mode    string `json:"mode,omitempty"`
}

type versionMeta struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Created int64  `json:"created"`
	Mode    string `json:"mode,omitempty"`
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

func (s *Store) replaceFile(root *os.Root, path string, data []byte) error {
	info, err := root.Lstat(filepath.FromSlash(path))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return errors.New("只能覆盖普通文件")
		}
		if err := s.snapshotVersion(root, path, info); err != nil {
			return err
		}
		if err := root.Remove(filepath.FromSlash(path)); err != nil {
			return err
		}
	}
	f, err := root.OpenFile(filepath.FromSlash(path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		_ = root.Remove(filepath.FromSlash(path))
		return err
	}
	return closeErr
}

func (s *Store) snapshotVersion(root *os.Root, path string, info os.FileInfo) error {
	if info.Size() > maxTransfer {
		return errors.New("文件超过版本保留上限")
	}
	if err := root.Mkdir(versionName, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	id, err := versionID()
	if err != nil {
		return err
	}
	slot := filepath.Join(versionName, id)
	if err := root.Mkdir(slot, 0o700); err != nil {
		return err
	}
	if err := copyRegular(root, filepath.FromSlash(path), filepath.Join(slot, "content")); err != nil {
		_ = removeTree(root, slot)
		return err
	}
	meta := versionMeta{ID: id, Path: path, Created: time.Now().Unix(), Mode: formatMode(info.Mode())}
	raw, err := json.Marshal(meta)
	if err != nil {
		_ = removeTree(root, slot)
		return err
	}
	if err := writeRootFile(root, filepath.Join(slot, "meta.json"), raw); err != nil {
		_ = removeTree(root, slot)
		return err
	}
	return s.pruneVersions(root, path)
}

func (s *Store) listVersions(root *os.Root, path string) (json.RawMessage, error) {
	if path == "" || path == "." || !valid(path) {
		return nil, errors.New("请选择文件")
	}
	dir, err := root.Open(versionName)
	if errors.Is(err, os.ErrNotExist) {
		return json.Marshal([]FileVersion{})
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(1024)
	if err != nil {
		return nil, err
	}
	out := make([]FileVersion, 0)
	for _, entry := range entries {
		item, err := readVersion(root, entry.Name())
		if err != nil || item.Path != path {
			continue
		}
		out = append(out, item)
	}
	return json.Marshal(out)
}

func (s *Store) restoreVersion(root *os.Root, id string) (json.RawMessage, error) {
	meta, slot, err := versionSlot(root, id)
	if err != nil {
		return nil, err
	}
	if !valid(meta.Path) {
		return nil, errors.New("版本记录的路径无效")
	}
	target := filepath.FromSlash(meta.Path)
	if info, err := root.Lstat(target); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, errors.New("只能还原普通文件")
		}
		if err := s.snapshotVersion(root, meta.Path, info); err != nil {
			return nil, err
		}
		if err := root.Remove(target); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	} else if parent := filepath.Dir(target); parent != "." {
		if err := root.MkdirAll(parent, 0o750); err != nil {
			return nil, err
		}
	}
	if err := copyRegular(root, filepath.Join(slot, "content"), target); err != nil {
		return nil, err
	}
	if meta.Mode != "" {
		if perm, err := parseFileMode(meta.Mode); err == nil {
			_ = root.Chmod(target, perm)
		}
	}
	return json.Marshal(map[string]string{"path": meta.Path})
}

func (s *Store) pruneVersions(root *os.Root, path string) error {
	raw, err := s.listVersions(root, path)
	if err != nil {
		return err
	}
	var items []FileVersion
	if err := json.Unmarshal(raw, &items); err != nil {
		return err
	}
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].Created > items[i].Created {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
	for _, item := range items[min(len(items), maxVersionsEach):] {
		if err := removeTree(root, filepath.Join(versionName, item.ID)); err != nil {
			return err
		}
	}
	return nil
}

func readVersion(root *os.Root, id string) (FileVersion, error) {
	meta, err := readVersionMeta(root, filepath.Join(versionName, id))
	if err != nil {
		return FileVersion{}, err
	}
	st, err := root.Stat(filepath.Join(versionName, id, "content"))
	if err != nil {
		return FileVersion{}, err
	}
	return FileVersion{ID: meta.ID, Path: meta.Path, Size: st.Size(), Created: meta.Created, Mode: meta.Mode}, nil
}

func versionSlot(root *os.Root, id string) (versionMeta, string, error) {
	if id == "" || strings.ContainsAny(id, `/\`) || !filepath.IsLocal(id) {
		return versionMeta{}, "", errors.New("无效版本")
	}
	slot := filepath.Join(versionName, id)
	meta, err := readVersionMeta(root, slot)
	return meta, slot, err
}

func readVersionMeta(root *os.Root, slot string) (versionMeta, error) {
	raw, err := readRootFile(root, filepath.Join(slot, "meta.json"), 4096)
	if err != nil {
		return versionMeta{}, err
	}
	var meta versionMeta
	if err := json.Unmarshal(raw, &meta); err != nil || meta.ID == "" || meta.Path == "" {
		return versionMeta{}, errors.New("版本记录损坏")
	}
	return meta, nil
}

func copyRegular(root *os.Root, src, dst string) error {
	in, err := root.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("仅支持普通文件")
	}
	out, err := root.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(in, info.Size()))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func versionID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func formatMode(mode os.FileMode) string {
	return strconv.FormatUint(uint64(mode.Perm()), 8)
}
