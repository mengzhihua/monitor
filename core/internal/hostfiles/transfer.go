package hostfiles

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const MaxTransfer = 128 << 20
const stagePrefix = ".monitor-upload-"

// Keep one in-progress upload per host. Its directory handle stays anchored
// even if another process moves the directory while chunks are in flight.
type upload struct {
	id, path, name, temporary string
	transferKey               string
	initial                   os.FileInfo
	dir                       *os.Root
	file                      *os.File
	size, written             int64
	overwrite                 bool
	timer                     *time.Timer
}

func (s *Store) clearUpload() {
	u := s.upload
	u.timer.Stop()
	u.file.Close()
	if st, err := u.dir.Lstat(u.temporary); err == nil && os.SameFile(st, u.initial) {
		u.dir.Remove(u.temporary)
	}
	if u.transferKey != "" && s.transferDir != "" {
		os.Remove(filepath.Join(s.transferDir, stageReceipt))
	}
	u.dir.Close()
	s.upload = nil
}
func (s *Store) transfer(root *os.Root, action, path string, args map[string]string) (json.RawMessage, error) {
	if action == "read-chunk" {
		off, err := strconv.ParseInt(args["offset"], 10, 64)
		if err != nil || off < 0 {
			return nil, errors.New("无效偏移")
		}
		st, err := root.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() || st.Size() > MaxTransfer || off > st.Size() {
			return nil, errors.New("不支持的文件类型或大小")
		}
		f, err := root.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		actual, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if !os.SameFile(st, actual) {
			return nil, errors.New("文件已变化，请重新下载")
		}
		size := actual.Size()
		if size > MaxTransfer || off > size {
			return nil, errors.New("文件已变化，请重新下载")
		}
		id, err := downloadFileID(f, actual)
		if err != nil {
			return nil, err
		}
		revision := fmt.Sprintf("%d/%d/%s", size, actual.ModTime().UnixNano(), id)
		if expected := args["revision"]; expected != "" && expected != revision {
			return nil, errors.New("文件已变化，请重新下载")
		}
		data := make([]byte, min(int64(MaxBytes), size-off))
		if _, err := f.ReadAt(data, off); err != nil {
			return nil, err
		}
		after, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if after.Size() != size || !after.ModTime().Equal(actual.ModTime()) {
			return nil, errors.New("文件已变化，请重新下载")
		}
		return json.Marshal(map[string]any{"data": data, "size": size, "revision": revision})
	}
	if action == "upload-start" {
		key := args["transfer_key"]
		if key != "" {
			if _, err := hex.DecodeString(key); err != nil || len(key) != 64 || args["overwrite"] == "1" {
				return nil, errors.New("无效的传输标识")
			}
		}
		size, err := strconv.ParseInt(args["size"], 10, 64)
		if err != nil || size <= MaxBytes || size > MaxTransfer {
			return nil, errors.New("文件大小超出范围")
		}
		if old := s.upload; old != nil {
			if key == "" || old.transferKey != key || old.path != path || old.size != size {
				return nil, errors.New("此主机有上传任务正在进行")
			}
			s.clearUpload()
		}
		dir, err := root.OpenRoot(filepath.Dir(path))
		if err != nil {
			return nil, err
		}
		name := filepath.Base(path)
		overwrite := args["overwrite"] == "1"
		if info, err := dir.Lstat(name); err == nil {
			if !overwrite || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
				dir.Close()
				return nil, errors.New("目标已存在或无法访问")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			dir.Close()
			return nil, err
		}
		id := rand.Text()
		temporary := stagePrefix + rand.Text()
		file, err := dir.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			dir.Close()
			return nil, err
		}
		initial, err := file.Stat()
		if err != nil {
			file.Close()
			dir.Remove(temporary)
			dir.Close()
			return nil, err
		}
		u := &upload{initial: initial, id: id, path: path, name: name, temporary: temporary, dir: dir, file: file, size: size, overwrite: overwrite}
		if key != "" && s.transferDir != "" {
			if err := u.track(s.transferDir); err != nil {
				file.Close()
				dir.Remove(temporary)
				dir.Close()
				return nil, errors.New("目标主机无法保存传输暂存记录")
			}
		}
		u.transferKey = key
		s.upload = u
		u.timer = time.AfterFunc(2*time.Minute, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.upload == u {
				s.clearUpload()
			}
		})
		return json.Marshal(id)
	}
	u := s.upload
	if u == nil || args["id"] != u.id {
		return nil, errors.New("上传任务已结束，请重新上传")
	}
	if u.path != path {
		return nil, errors.New("上传路径与任务不匹配")
	}
	switch action {
	case "upload-cancel":
		s.clearUpload()
	case "upload-chunk":
		offset, err := strconv.ParseInt(args["offset"], 10, 64)
		if err != nil || offset != u.written {
			return nil, errors.New("上传进度不匹配")
		}
		data, err := base64.StdEncoding.DecodeString(args["data"])
		if err != nil || len(data) == 0 || len(data) > MaxBytes || offset+int64(len(data)) > u.size {
			return nil, errors.New("无效文件块")
		}
		if _, err = u.file.Write(data); err != nil {
			s.clearUpload()
			return nil, err
		}
		u.written += int64(len(data))
		u.timer.Reset(2 * time.Minute)
	case "upload-finish":
		if u.written != u.size {
			return nil, errors.New("上传尚未完成")
		}
		defer s.clearUpload()
		staged, err := u.file.Stat()
		if err != nil || staged.Size() != u.size {
			return nil, errors.New("上传临时文件已变化")
		}
		if err := checkCurrent(u.dir, u.temporary, staged); err != nil {
			return nil, err
		}
		if u.overwrite {
			if info, err := u.dir.Lstat(u.name); err == nil {
				if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
					return nil, errors.New("只能覆盖普通文件")
				}
				if _, err = u.file.Seek(0, 0); err != nil {
					return nil, err
				}
				same, err := sameContents(u.dir, u.name, info, u.file, u.size)
				if err != nil {
					return nil, err
				}
				if err = u.file.Close(); err != nil {
					return nil, err
				}
				if !same {
					if err = s.publishReplacement(root, u.dir, filepath.ToSlash(u.path), u.temporary, info); err != nil {
						return nil, err
					}
				}
				return json.RawMessage("null"), nil
			} else if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
		if err := u.file.Close(); err != nil {
			return nil, err
		}
		// Publish only the complete file; Link cannot replace an existing name.
		if err := u.dir.Link(u.temporary, u.name); err != nil {
			return nil, err
		}
	}
	return json.RawMessage("null"), nil
}
