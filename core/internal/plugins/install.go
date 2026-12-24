package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxInstallZip      = 32 << 20
	maxInstallFiles    = 2048
	maxInstallUnpacked = 64 << 20
)

// Install unpacks a local zip into plugins.dir/<id> after validating plugin.json.
// Path traversal, absolute names and symlinks are rejected. Existing package
// directories are left untouched.
func (m *Manager) Install(ctx context.Context, archive io.Reader, size int64) (Catalog, error) {
	if err := m.acquire(ctx); err != nil {
		return m.Catalog(), err
	}
	defer m.release()
	if err := m.install(ctx, archive, size); err != nil {
		return m.Catalog(), err
	}
	return m.Catalog(), nil
}

func (m *Manager) install(ctx context.Context, archive io.Reader, size int64) error {
	m.mu.Lock()
	running := m.running
	m.mu.Unlock()
	if !running || m.initErr != nil || m.runCtx.Err() != nil {
		return ErrUnavailable
	}
	if m.opt.Dir == "" {
		return fmt.Errorf("%w: plugin directory is not configured", ErrInvalid)
	}
	if size <= 0 || size > maxInstallZip {
		return fmt.Errorf("%w: plugin archive must be 1 byte to 32 MiB", ErrInvalid)
	}
	raw, err := io.ReadAll(io.LimitReader(archive, maxInstallZip+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > maxInstallZip {
		return fmt.Errorf("%w: plugin archive exceeds 32 MiB", ErrInvalid)
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return fmt.Errorf("%w: cannot read plugin archive", ErrInvalid)
	}
	prefix, manifestBytes, err := inspectPluginZip(reader)
	if err != nil {
		return err
	}
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(manifestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return fmt.Errorf("%w: invalid manifest JSON or unknown fields", ErrInvalid)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("%w: manifest must contain one JSON object", ErrInvalid)
	}
	if !packageID.MatchString(manifest.ID) {
		return fmt.Errorf("%w: manifest id must be a lowercase package name", ErrInvalid)
	}
	if err := os.MkdirAll(m.opt.Dir, 0o755); err != nil {
		return err
	}
	dest := filepath.Join(m.opt.Dir, manifest.ID)
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("%w: plugin %s is already installed", ErrInvalid, manifest.ID)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp, err := os.MkdirTemp(m.opt.Dir, ".install-"+manifest.ID+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := extractPluginZip(reader, prefix, tmp); err != nil {
		return err
	}
	if manifest.Command != "" {
		_ = os.Chmod(filepath.Join(tmp, filepath.FromSlash(manifest.Command)), 0o755)
	}
	if _, _, err := readManifest(ctx, filepath.Join(tmp, "plugin.json"), manifest.ID); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	if err := m.rescan(context.WithoutCancel(ctx)); err != nil {
		_ = os.RemoveAll(dest)
		return err
	}
	return nil
}

func inspectPluginZip(reader *zip.Reader) (string, []byte, error) {
	if len(reader.File) == 0 || len(reader.File) > maxInstallFiles {
		return "", nil, fmt.Errorf("%w: plugin archive is empty or has too many files", ErrInvalid)
	}
	var prefix string
	var manifest []byte
	var unpacked uint64
	for _, item := range reader.File {
		name, err := safeZipName(item.Name)
		if err != nil {
			return "", nil, err
		}
		if item.FileInfo().Mode()&os.ModeSymlink != 0 || !item.FileInfo().IsDir() && !item.FileInfo().Mode().IsRegular() {
			return "", nil, fmt.Errorf("%w: plugin archive contains a symlink or unsupported entry", ErrInvalid)
		}
		unpacked += item.UncompressedSize64
		if unpacked > maxInstallUnpacked {
			return "", nil, fmt.Errorf("%w: plugin archive expands beyond 64 MiB", ErrInvalid)
		}
		if name == "plugin.json" {
			if prefix != "" {
				return "", nil, fmt.Errorf("%w: plugin.json must be at the archive root or in one top-level directory", ErrInvalid)
			}
			manifest, err = readZipFile(item, 64<<10)
			if err != nil {
				return "", nil, err
			}
			continue
		}
		if strings.HasSuffix(name, "/plugin.json") && strings.Count(strings.TrimSuffix(name, "/plugin.json"), "/") == 0 {
			dir := strings.TrimSuffix(name, "/plugin.json")
			if prefix != "" && prefix != dir+"/" || manifest != nil && prefix == "" {
				return "", nil, fmt.Errorf("%w: plugin.json must be at the archive root or in one top-level directory", ErrInvalid)
			}
			prefix = dir + "/"
			manifest, err = readZipFile(item, 64<<10)
			if err != nil {
				return "", nil, err
			}
		}
	}
	if len(manifest) == 0 {
		return "", nil, fmt.Errorf("%w: plugin.json is missing", ErrInvalid)
	}
	if prefix != "" {
		for _, item := range reader.File {
			name, _ := safeZipName(item.Name)
			if name != strings.TrimSuffix(prefix, "/") && !strings.HasPrefix(name, prefix) {
				return "", nil, fmt.Errorf("%w: archive entries must stay inside the package directory", ErrInvalid)
			}
		}
	}
	return prefix, manifest, nil
}

func extractPluginZip(reader *zip.Reader, prefix, dest string) error {
	var files int
	var unpacked int64
	for _, item := range reader.File {
		name, err := safeZipName(item.Name)
		if err != nil {
			return err
		}
		if prefix != "" {
			if name == strings.TrimSuffix(prefix, "/") {
				continue
			}
			name = strings.TrimPrefix(name, prefix)
		}
		if name == "" || name == "." {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		if !strings.HasPrefix(target, dest+string(os.PathSeparator)) && target != dest {
			return fmt.Errorf("%w: plugin archive contains an invalid path", ErrInvalid)
		}
		if item.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		files++
		if files > maxInstallFiles {
			return fmt.Errorf("%w: plugin archive has too many files", ErrInvalid)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := item.Open()
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if item.Mode()&0o111 != 0 {
			mode = 0o755
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			in.Close()
			return err
		}
		written, copyErr := io.Copy(out, io.LimitReader(in, maxInstallUnpacked+1))
		closeErr := out.Close()
		in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		unpacked += written
		if unpacked > maxInstallUnpacked {
			return fmt.Errorf("%w: plugin archive expands beyond 64 MiB", ErrInvalid)
		}
	}
	return nil
}

func safeZipName(raw string) (string, error) {
	if raw == "" || strings.Contains(raw, `\`) || path.IsAbs(raw) {
		return "", fmt.Errorf("%w: plugin archive contains an invalid path", ErrInvalid)
	}
	for _, part := range strings.Split(raw, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: plugin archive contains an invalid path", ErrInvalid)
		}
	}
	name := path.Clean(raw)
	if name == "." || strings.HasPrefix(name, "../") {
		return "", fmt.Errorf("%w: plugin archive contains an invalid path", ErrInvalid)
	}
	return name, nil
}

func readZipFile(item *zip.File, limit int64) ([]byte, error) {
	in, err := item.Open()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	data, err := io.ReadAll(io.LimitReader(in, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: manifest must be a regular file of at most 64 KiB", ErrInvalid)
	}
	return data, nil
}
