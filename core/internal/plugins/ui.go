package plugins

import (
	"os"
	"path/filepath"
	"strings"
)

// OpenUI returns a regular file from an installed package ui/ directory.
// The plugin must currently be in the catalog and declare the ui capability.
func (m *Manager) OpenUI(id, rel string) (*os.File, os.FileInfo, error) {
	if m == nil || !packageID.MatchString(id) {
		return nil, nil, ErrNotFound
	}
	m.mu.Lock()
	var manifest *Manifest
	for _, p := range m.list {
		if p.spec.Name == id && p.spec.Source == "manifest" && p.spec.Manifest != nil {
			copy := *p.spec.Manifest
			if copy.UI != nil {
				ui := *copy.UI
				copy.UI = &ui
			}
			manifest = &copy
			break
		}
	}
	dir := m.opt.Dir
	m.mu.Unlock()
	if manifest == nil || !manifest.allowsUI() || manifest.UI == nil || dir == "" {
		return nil, nil, ErrNotFound
	}
	if rel == "" {
		rel = strings.TrimPrefix(filepath.ToSlash(manifest.UI.Entry), "ui/")
	}
	if rel == "" || strings.Contains(rel, "..") {
		return nil, nil, ErrInvalid
	}
	path, err := packageUIFile(filepath.Join(dir, id), filepath.ToSlash(filepath.Join("ui", rel)))
	if err != nil {
		return nil, nil, ErrNotFound
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil, ErrNotFound
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return file, info, nil
}

func (m *Manager) UIEntry(id string) (string, error) {
	file, _, err := m.OpenUI(id, "")
	if err != nil {
		return "", err
	}
	file.Close()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.list {
		if p.spec.Name == id && p.spec.Manifest != nil && p.spec.Manifest.UI != nil {
			return strings.TrimPrefix(filepath.ToSlash(p.spec.Manifest.UI.Entry), "ui/"), nil
		}
	}
	return "", ErrNotFound
}
