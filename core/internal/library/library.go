// Package library indexes photos and media files inside the host file root.
package library

import (
	"errors"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxItems = 500
	maxWalk  = 20000
	maxBytes = 128 << 20
)

type Item struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

func Scan(dir, kind string) ([]Item, error) {
	if dir == "" {
		return nil, errors.New("此主机未配置文件目录")
	}
	if kind != "photo" && kind != "media" {
		return nil, errors.New("无效媒体类型")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	out := make([]Item, 0)
	visited := 0
	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == "." {
			return nil
		}
		if reserved(entry.Name()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		visited++
		if visited > maxWalk {
			return fs.SkipAll
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		itemKind := classify(entry.Name())
		if kind == "photo" && itemKind != "photo" {
			return nil
		}
		if kind == "media" && itemKind != "audio" && itemKind != "video" {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		out = append(out, Item{Path: filepath.ToSlash(path), Name: entry.Name(), Kind: itemKind, Size: info.Size(), Modified: info.ModTime().Unix()})
		if len(out) >= maxItems {
			return fs.SkipAll
		}
		return nil
	})
	return out, err
}

func Open(dir, rel string) (*os.File, fs.FileInfo, string, error) {
	if dir == "" || !valid(rel) {
		return nil, nil, "", errors.New("无效路径")
	}
	kind := classify(rel)
	if kind == "" {
		return nil, nil, "", errors.New("仅支持照片和影音文件")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, "", err
	}
	defer root.Close()
	info, err := root.Lstat(filepath.FromSlash(rel))
	if err != nil {
		return nil, nil, "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxBytes {
		return nil, nil, "", errors.New("不支持的文件类型或大小")
	}
	file, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, nil, "", err
	}
	ctype := mime.TypeByExtension(strings.ToLower(filepath.Ext(rel)))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	return file, info, ctype, nil
}

func classify(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp":
		return "photo"
	case ".mp3", ".flac", ".wav", ".aac", ".ogg", ".m4a":
		return "audio"
	case ".mp4", ".webm", ".mkv", ".mov":
		return "video"
	}
	return ""
}

func reserved(name string) bool {
	return strings.HasPrefix(name, ".monitor-")
}

func valid(path string) bool {
	if path == "" || path == "." {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." || reserved(part) {
			return false
		}
	}
	return !strings.ContainsAny(path, "\\:\x00") && filepath.IsLocal(filepath.FromSlash(path))
}
