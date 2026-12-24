package hostfiles

import (
	"archive/zip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const backupName = ".monitor-backups"

type Backup struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Created int64  `json:"created"`
	Size    int64  `json:"size"`
}

type backupMeta struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Created int64  `json:"created"`
}

func (s *Store) createBackup(root *os.Root, src string) (json.RawMessage, error) {
	src = filepath.ToSlash(src)
	if src == "" || src == "." || !valid(src) {
		return nil, errors.New("请选择要备份的目录")
	}
	if strings.HasPrefix(src, backupName+"/") || src == backupName {
		return nil, errors.New("不能备份备份目录")
	}
	info, err := root.Lstat(filepath.FromSlash(src))
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("不支持符号链接")
	}
	if !info.IsDir() {
		return nil, errors.New("请选择目录")
	}
	if err := rejectBackupSymlinks(root, filepath.FromSlash(src)); err != nil {
		return nil, err
	}
	if err := root.Mkdir(backupName, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	id, err := backupID()
	if err != nil {
		return nil, err
	}
	slot := filepath.Join(backupName, id)
	if err := root.Mkdir(slot, 0o700); err != nil {
		return nil, err
	}
	archive := filepath.Join(slot, "archive.zip")
	file, err := root.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = removeTree(root, slot)
		return nil, err
	}
	zw := zip.NewWriter(file)
	var budget treeBudget
	writeErr := addZip(root, zw, filepath.FromSlash(src), filepath.Base(src), info, &budget)
	closeErr := zw.Close()
	fileErr := file.Close()
	if writeErr == nil {
		writeErr = closeErr
	}
	if writeErr == nil {
		writeErr = fileErr
	}
	if writeErr != nil {
		_ = removeTree(root, slot)
		return nil, writeErr
	}
	meta := backupMeta{ID: id, Name: filepath.Base(src), Path: src, Created: time.Now().Unix()}
	raw, err := json.Marshal(meta)
	if err != nil {
		_ = removeTree(root, slot)
		return nil, err
	}
	if err := writeRootFile(root, filepath.Join(slot, "meta.json"), raw); err != nil {
		_ = removeTree(root, slot)
		return nil, err
	}
	st, err := root.Stat(archive)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Backup{ID: id, Name: meta.Name, Path: meta.Path, Created: meta.Created, Size: st.Size()})
}

func (s *Store) listBackups(root *os.Root) (json.RawMessage, error) {
	dir, err := root.Open(backupName)
	if errors.Is(err, os.ErrNotExist) {
		return json.Marshal([]Backup{})
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(1024)
	if err != nil {
		return nil, err
	}
	out := make([]Backup, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		item, err := readBackup(root, entry.Name())
		if err != nil {
			continue
		}
		out = append(out, item)
	}
	return json.Marshal(out)
}

func (s *Store) restoreBackup(root *os.Root, id string) (json.RawMessage, error) {
	meta, slot, err := backupSlot(root, id)
	if err != nil {
		return nil, err
	}
	parent := filepath.ToSlash(filepath.Dir(filepath.FromSlash(meta.Path)))
	if parent == "." {
		parent = "."
	}
	if !valid(meta.Path) {
		return nil, errors.New("备份记录的路径无效")
	}
	dest := parent
	if dest != "." && !valid(dest) {
		return nil, errors.New("备份记录的路径无效")
	}
	if dest != "." {
		if err := root.MkdirAll(filepath.FromSlash(dest), 0o750); err != nil {
			return nil, err
		}
	}
	restored, err := restoreArchive(root, filepath.Join(slot, "archive.zip"), dest, meta.Name)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]string{"path": restored})
}

func restoreArchive(root *os.Root, src, destDir, name string) (string, error) {
	info, err := root.Lstat(src)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxTreeBytes {
		return "", errors.New("压缩包超出范围")
	}
	file, err := root.Open(src)
	if err != nil {
		return "", err
	}
	defer file.Close()
	reader, err := zip.NewReader(file, info.Size())
	if err != nil {
		return "", errors.New("无法读取压缩包")
	}
	folderName, err := availableName(root, destDir, name)
	if err != nil {
		return "", err
	}
	folder := filepath.FromSlash(joinSlash(destDir, folderName))
	if err = root.Mkdir(folder, 0o750); err != nil {
		return "", err
	}
	var budget treeBudget
	prefix := name + "/"
	for _, item := range reader.File {
		raw := item.Name
		if raw == name || raw == prefix {
			continue
		}
		if strings.HasPrefix(raw, prefix) {
			item.Name = strings.TrimPrefix(raw, prefix)
		}
		if err = unzipOne(root, folder, item, &budget); err != nil {
			_ = removeTree(root, folder)
			return "", err
		}
	}
	return filepath.ToSlash(joinSlash(destDir, folderName)), nil
}

func (s *Store) deleteBackup(root *os.Root, id string) error {
	_, slot, err := backupSlot(root, id)
	if err != nil {
		return err
	}
	return removeTree(root, slot)
}

func backupSlot(root *os.Root, id string) (backupMeta, string, error) {
	if id == "" || strings.ContainsAny(id, `/\`) || !filepath.IsLocal(id) {
		return backupMeta{}, "", errors.New("无效备份")
	}
	slot := filepath.Join(backupName, id)
	meta, err := readBackupMeta(root, slot)
	return meta, slot, err
}

func readBackup(root *os.Root, id string) (Backup, error) {
	meta, err := readBackupMeta(root, filepath.Join(backupName, id))
	if err != nil {
		return Backup{}, err
	}
	st, err := root.Stat(filepath.Join(backupName, id, "archive.zip"))
	if err != nil {
		return Backup{}, err
	}
	return Backup{ID: meta.ID, Name: meta.Name, Path: meta.Path, Created: meta.Created, Size: st.Size()}, nil
}

func readBackupMeta(root *os.Root, slot string) (backupMeta, error) {
	raw, err := readRootFile(root, filepath.Join(slot, "meta.json"), 4096)
	if err != nil {
		return backupMeta{}, err
	}
	var meta backupMeta
	if err := json.Unmarshal(raw, &meta); err != nil || meta.ID == "" || meta.Path == "" {
		return backupMeta{}, errors.New("备份记录损坏")
	}
	return meta, nil
}

func rejectBackupSymlinks(root *os.Root, src string) error {
	info, err := root.Lstat(src)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("不支持符号链接")
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := readEntries(root, src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := rejectBackupSymlinks(root, filepath.Join(src, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func backupID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func writeRootFile(root *os.Root, path string, data []byte) error {
	f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func readRootFile(root *os.Root, path string, limit int64) ([]byte, error) {
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("无法读取备份记录")
	}
	buf := make([]byte, info.Size())
	_, err = f.Read(buf)
	return buf, err
}
