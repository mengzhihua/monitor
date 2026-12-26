package hostfiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
)

const maxSlotMeta = 4096

// Check the encoded size before copying any content. A record the reader
// cannot load would leave an invisible backup or version on disk.
func slotMetadata(meta any) ([]byte, error) {
	raw, err := json.Marshal(meta)
	if len(raw) > maxSlotMeta {
		return nil, errors.New("存储记录的路径过长")
	}
	return raw, err
}

// Read all directory batches. A single ReadDir(n) misses later slots and
// returns EOF after the last backup has been removed.
func walkSlots(root *os.Root, folder string, visit func(string)) error {
	st, err := root.Lstat(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("存储目录无效")
	}
	dir, err := root.Open(folder)
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		entries, err := dir.ReadDir(128)
		if err != nil && err != io.EOF {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				visit(entry.Name())
			}
		}
		if err == io.EOF {
			return nil
		}
	}
}

func writeFile(root *os.Root, name string, data []byte) error {
	return writeCopy(root, name, bytes.NewReader(data), int64(len(data)), "")
}

func readFile(root *os.Root, name string) ([]byte, error) {
	st, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxSlotMeta {
		return nil, errors.New("存储记录无效")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data := make([]byte, st.Size())
	_, err = io.ReadFull(f, data)
	return data, err
}

// Keep version content independent of the live inode. A short source must
// never be published as a complete file.
func writeCopy(root *os.Root, dst string, src io.Reader, size int64, mode string) error {
	out, err := root.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.CopyN(out, src, size)
	if err == nil && mode != "" {
		var perm os.FileMode
		if perm, err = parseFileMode(mode); err == nil {
			err = out.Chmod(perm)
		}
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = root.Remove(dst)
	}
	return err
}
