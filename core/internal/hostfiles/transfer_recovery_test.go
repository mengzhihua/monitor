package hostfiles

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransferReclaim(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	defer s.Close()
	if err := s.RecoverTransfers(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	start := func(key, path string) error {
		_, err := s.Run("upload-start", map[string]string{"path": path, "transfer_key": key, "size": "1048576"})
		return err
	}
	key := strings.Repeat("a", 64)
	if err := start(key, "data"); err != nil {
		t.Fatal(err)
	}
	old := s.upload
	if start("", "data") == nil || start(strings.Repeat("b", 64), "data") == nil || start(key, "other") == nil || s.upload != old {
		t.Fatal("unrelated upload displaced stage")
	}
	if err := start(key, "data"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, old.temporary)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("left old stage")
	}
	cancel := func(u *upload) error {
		_, err := s.Run("upload-cancel", map[string]string{"path": "data", "id": u.id})
		return err
	}
	if cancel(old) == nil || cancel(s.upload) != nil {
		t.Fatal("wrong upload canceled")
	}
	if start("", "data") != nil || start(key, "data") == nil || start("", "data") == nil {
		t.Fatal("ordinary upload displaced")
	}
	if _, err := os.Stat(filepath.Join(s.transferDir, stageReceipt)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected receipt")
	}
}

func TestTransferStageRecovery(t *testing.T) {
	for _, replace := range []bool{false, true} {
		dir, private := t.TempDir(), t.TempDir()
		s := &Store{Dir: dir}
		if err := s.RecoverTransfers(private); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(dir, "folder"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Run("upload-start", map[string]string{"path": "folder/data", "transfer_key": strings.Repeat("a", 64), "size": "1048576"}); err != nil {
			t.Fatal(err)
		}
		u := s.upload
		u.timer.Stop()
		if _, err := u.file.WriteString("incomplete"); err != nil {
			t.Fatal(err)
		}
		u.file.Close()
		u.dir.Close()
		name := filepath.Join(dir, "folder", u.temporary)
		if replace {
			if err := os.Rename(name, name+"-old"); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte("other"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		next := &Store{Dir: dir}
		err := next.RecoverTransfers(private)
		if (err != nil) != replace {
			t.Fatalf("replaced=%t recovery error %v", replace, err)
		}
		data, err := os.ReadFile(name)
		if replace && string(data) != "other" || !replace && !errors.Is(err, os.ErrNotExist) {
			t.Fatal("incorrect stage cleanup")
		}
		if err := next.RecoverTransfers(private); err != nil {
			t.Fatal(err)
		}
	}
}
