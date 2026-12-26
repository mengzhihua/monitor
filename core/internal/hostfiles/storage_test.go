package hostfiles

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestBackupRejectsUnreadableMetadataBeforeCopy(t *testing.T) {
	// Each ampersand expands to six bytes in JSON. The three components
	// fit on disk but the path and display name together exceed the limit.
	s := &Store{Dir: t.TempDir()}
	defer s.Close()
	part := strings.Repeat("&", 180)
	path := strings.Join([]string{part, part, part}, "/")
	if err := os.MkdirAll(filepath.Join(s.Dir, filepath.FromSlash(path)), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run("backup-create", map[string]string{"path": path}); err == nil || !strings.Contains(err.Error(), "路径过长") {
		t.Fatal("expected encoded metadata limit", err)
	}
	slots, err := os.ReadDir(filepath.Join(s.Dir, backupName))
	if len(slots) != 0 || (err != nil && !os.IsNotExist(err)) {
		t.Fatal("unreachable backup", slots, err)
	}
}

func versions(t *testing.T, s *Store, path string) []FileVersion {
	t.Helper()
	raw, err := s.Run("versions-list", map[string]string{"path": path})
	if err != nil {
		t.Fatal(err)
	}
	var items []FileVersion
	if err = json.Unmarshal(raw, &items); err != nil || items == nil {
		t.Fatalf("versions: %s %v", raw, err)
	}
	return items
}

func put(t *testing.T, s *Store, name string, data []byte) {
	t.Helper()
	args := map[string]string{"path": name, "overwrite": "1"}
	run := func(action string) json.RawMessage {
		t.Helper()
		response, err := s.Run(action, args)
		if err != nil {
			t.Fatal(action, err)
		}
		return response
	}
	if len(data) <= MaxBytes {
		args["data"] = base64.StdEncoding.EncodeToString(data)
		run("upload")
		return
	}
	args["size"] = strconv.Itoa(len(data))
	var id string
	if err := json.Unmarshal(run("upload-start"), &id); err != nil {
		t.Fatal(err)
	}
	args["id"] = id
	for pos := 0; pos < len(data); pos += MaxBytes {
		args["data"] = base64.StdEncoding.EncodeToString(data[pos:min(pos+MaxBytes, len(data))])
		args["offset"] = strconv.Itoa(pos)
		run("upload-chunk")
	}
	run("upload-finish")
}

func TestUnchangedUploadAndRestorePreserveFileAndVersionBudget(t *testing.T) {
	for _, size := range []int{0, 1, 32769, MaxBytes, MaxBytes + 19} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			s := &Store{Dir: t.TempDir()}
			defer s.Close()
			const name = "same.bin"
			target := filepath.Join(s.Dir, name)
			data := make([]byte, size)
			put(t, s, name, data)
			before, err := os.Stat(target)
			if err != nil {
				t.Fatal(err)
			}
			put(t, s, name, data)
			after, err := os.Stat(target)
			if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) || len(versions(t, s, name)) != 0 {
				t.Fatalf("identical upload modified file: %v", err)
			}
			next := bytes.Clone(data)
			if size > 0 {
				next[size-1]++
			} else {
				next = []byte{1}
			}
			put(t, s, name, next)
			items := versions(t, s, name)
			if len(items) != 1 || items[0].Size != int64(size) {
				t.Fatal(items)
			}
			for range 2 {
				if _, err = s.Run("versions-restore", map[string]string{"id": items[0].ID}); err != nil {
					t.Fatal(err)
				}
			}
			got, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(got, data) || len(versions(t, s, name)) != 2 {
				t.Fatal("restore changed content or retained redundant version", err)
			}
			if files, err := os.ReadDir(s.Dir); err != nil || len(files) != 2 {
				t.Fatal("staging file leaked", files, err)
			}
		})
	}
}

func TestRestoreOldestAtLimitAndLegacySlot(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	defer s.Close()
	const name = "dir/item"
	const legacy = "1234567890abcdef"
	slot := filepath.Join(s.Dir, versionName, legacy)
	if err := os.MkdirAll(slot, 0700); err != nil {
		t.Fatal(err)
	}
	for file, value := range map[string]string{"meta.json": `{"id":"1234567890abcdef","path":"dir/item","created":1,"mode":"600"}`, "content": "legacy"} {
		if err := os.WriteFile(filepath.Join(slot, file), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Run("versions-restore", map[string]string{"id": legacy}); err != nil {
		t.Fatal(err)
	}
	for i := range maxVersionsEach {
		put(t, s, name, []byte{byte(i)})
	}
	items := versions(t, s, name)
	if len(items) != maxVersionsEach {
		t.Fatal(len(items))
	}
	if _, err := os.Stat(slot); !os.IsNotExist(err) {
		t.Fatalf("expired legacy version: %v", err)
	}
	id := items[len(items)-1].ID
	if _, err := s.Run("versions-restore", map[string]string{"id": id}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(s.Dir, name))
	if err != nil || string(got) != "legacy" || len(versions(t, s, name)) != maxVersionsEach {
		t.Fatalf("oldest version not restored: %q %v", got, err)
	}
}

func TestSlotsWalkBeyondFirstBatchAndRejectForeignMetadata(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	defer s.Close()
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = root.Mkdir(versionName, 0700); err != nil {
		t.Fatal(err)
	}
	for i := range 1030 {
		if err = root.Mkdir(filepath.Join(versionName, fmt.Sprintf("other-%d", i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	if err = walkSlots(root, versionName, func(string) { count++ }); err != nil || count != 1030 {
		t.Fatal(count, err)
	}
	slot := filepath.Join(versionName, "wrong")
	if err = root.Mkdir(slot, 0700); err != nil {
		t.Fatal(err)
	}
	if err = writeFile(root, filepath.Join(slot, "meta.json"), []byte(`{"id":"unrelated","path":"item"}`)); err != nil {
		t.Fatal(err)
	}
	if _, _, err = versionSlot(root, "wrong"); err == nil {
		t.Fatal("foreign ID accepted")
	}
	put(t, s, "item", []byte("one"))
	put(t, s, "item", []byte("two"))
	if items := versions(t, s, "item"); len(items) != 1 {
		t.Fatal(items)
	}
	if err = root.Mkdir(backupName, 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Run("backup-list", nil); err != nil || string(got) != "[]" {
		t.Fatal(string(got), err)
	}
}

func TestFailedStageKeepsOldFileAndHistory(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	defer s.Close()
	put(t, s, "name", []byte("old"))
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = writeCopy(root, "short", bytes.NewReader(nil), 10, ""); err != io.EOF {
		t.Fatalf("short read: %v", err)
	}
	if _, err = root.Stat("short"); !os.IsNotExist(err) {
		t.Fatal("leaked temporary file")
	}
	info, err := root.Stat("name")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.publishReplacement(root, root, "name", "missing", info); err == nil {
		t.Fatal("missing staged data accepted")
	}
	if got, e := root.ReadFile("name"); e != nil || string(got) != "old" || len(versions(t, s, "name")) != 0 {
		t.Fatal("failed save lost original or leaked a version", e)
	}
}

func TestUploadBoundToOriginalPath(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	defer s.Close()
	args := map[string]string{"path": "a", "size": strconv.Itoa(MaxBytes + 1), "overwrite": "1"}
	body, err := s.Run("upload-start", args)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err = json.Unmarshal(body, &id); err != nil {
		t.Fatal(err)
	}
	args["id"], args["path"], args["offset"], args["data"] = id, "b", "0", "YQ=="
	if _, err = s.Run("upload-chunk", args); err == nil {
		t.Fatal("changed path accepted")
	}
	args["path"] = "a"
	if _, err = s.Run("upload-cancel", args); err != nil {
		t.Fatal(err)
	}
	if items, err := os.ReadDir(s.Dir); err != nil || len(items) > 0 {
		t.Fatal("staging leak", items, err)
	}
}
