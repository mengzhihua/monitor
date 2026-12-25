// Package rsyncd inventories local rsync daemon modules.
package rsyncd

import (
	"bufio"
	"os"
	"strings"
)

type Module struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

type Snapshot struct {
	Modules []Module `json:"modules"`
	Reason  string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	raw, err := os.ReadFile("/etc/rsyncd.conf")
	if err != nil {
		return Snapshot{Modules: []Module{}, Reason: "未找到 /etc/rsyncd.conf"}
	}
	return Snapshot{Modules: parse(string(raw))}
}

func parse(raw string) []Module {
	out := make([]Module, 0)
	var current *Module
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if current != nil {
				out = append(out, *current)
			}
			current = &Module{Name: strings.TrimSpace(line[1 : len(line)-1])}
			continue
		}
		if current == nil {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "path") {
			current.Path = strings.TrimSpace(value)
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
}
