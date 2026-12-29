package hostfiles

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// One in-flight upload per store. Never scan user directories for leftovers.
const stageReceipt = "active-upload.json"

type stageRecord struct {
	Directory, Temporary, Identity string
}

func (u *upload) track(dir string) error {
	id, err := downloadFileID(u.file, u.initial)
	if err != nil || id == "" {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return errors.New("invalid staging receipt directory")
	}
	f, err := os.OpenFile(filepath.Join(dir, stageReceipt), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	r := stageRecord{filepath.ToSlash(filepath.Dir(u.path)), u.temporary, id}
	if err = json.NewEncoder(f).Encode(r); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// RecoverTransfers runs before serving requests. Only the reserved random
// name and original file identity together authorize removing an orphan.
func (s *Store) RecoverTransfers(dir string) error {
	if dir == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.upload != nil {
		return ErrBusy
	}
	s.transferDir = dir
	name := filepath.Join(dir, stageReceipt)
	st, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("invalid transfer staging receipt")
	}
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(f, 32769))
	f.Close()
	if err != nil {
		return err
	}
	var r stageRecord
	if len(raw) > 32768 || json.Unmarshal(raw, &r) != nil || !valid(r.Directory) || r.Identity == "" ||
		!strings.HasPrefix(r.Temporary, stagePrefix) || len(r.Temporary) != len(stagePrefix)+26 ||
		strings.Trim(r.Temporary[len(stagePrefix):], "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		err = errors.New("invalid transfer staging receipt")
	} else {
		err = s.removeStage(r)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	return errors.Join(err, os.Remove(name))
}

func (s *Store) removeStage(r stageRecord) error {
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.OpenRoot(filepath.FromSlash(r.Directory))
	if err != nil {
		return err
	}
	defer dir.Close()
	st, err := dir.Lstat(r.Temporary)
	if err != nil {
		return err
	}
	changed := errors.New("transfer staging file changed, retained")
	if !st.Mode().IsRegular() {
		return changed
	}
	f, err := dir.OpenFile(r.Temporary, os.O_RDONLY|duplicateOpenFlags, 0)
	if err != nil {
		return err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(st, actual) {
		f.Close()
		return changed
	}
	id, err := downloadFileID(f, actual)
	f.Close()
	if err != nil || id != r.Identity || checkCurrent(dir, r.Temporary, actual) != nil {
		return changed
	}
	return dir.Remove(r.Temporary)
}
