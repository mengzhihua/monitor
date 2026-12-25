// Package proxyinv inventories local reverse-proxy server names and upstreams.
package proxyinv

import (
	"os"
	"path/filepath"
	"strings"
)

type Site struct {
	Name     string   `json:"name"`
	Listen   []string `json:"listen"`
	Upstream []string `json:"upstream"`
	Source   string   `json:"source"`
}

type Snapshot struct {
	Sites  []Site `json:"sites"`
	Reason string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Sites: []Site{}}
	for _, dir := range []string{"/etc/nginx/sites-enabled", "/etc/nginx/conf.d"} {
		out.Sites = append(out.Sites, scanNginxDir(dir)...)
	}
	if raw, err := os.ReadFile("/etc/nginx/nginx.conf"); err == nil {
		out.Sites = append(out.Sites, parseNginx("/etc/nginx/nginx.conf", string(raw))...)
	}
	if raw, err := os.ReadFile("/etc/caddy/Caddyfile"); err == nil {
		out.Sites = append(out.Sites, parseCaddy("/etc/caddy/Caddyfile", string(raw))...)
	}
	if len(out.Sites) == 0 {
		out.Reason = "未找到 nginx 或 Caddy 反向代理配置"
	}
	return out
}

func scanNginxDir(dir string) []Site {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]Site, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		out = append(out, parseNginx(path, string(raw))...)
	}
	return out
}

func parseNginx(source, raw string) []Site {
	out := make([]Site, 0)
	var current *Site
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "server") && strings.Contains(line, "{") {
			if current != nil {
				out = append(out, *current)
			}
			current = &Site{Listen: []string{}, Upstream: []string{}, Source: source}
			continue
		}
		if current == nil {
			continue
		}
		fields := strings.Fields(strings.TrimSuffix(line, ";"))
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "server_name":
			current.Name = strings.Join(fields[1:], " ")
		case "listen":
			current.Listen = append(current.Listen, fields[1])
		case "proxy_pass":
			current.Upstream = append(current.Upstream, fields[1])
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	for i := range out {
		if out[i].Name == "" {
			out[i].Name = filepath.Base(source)
		}
	}
	return out
}

func parseCaddy(source, raw string) []Site {
	out := make([]Site, 0)
	var current *Site
	depth := 0
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		if line == "" {
			continue
		}
		if line == "}" {
			if depth > 0 {
				depth--
			}
			if depth == 0 && current != nil {
				out = append(out, *current)
				current = nil
			}
			continue
		}
		if strings.HasSuffix(line, "{") {
			if depth == 0 {
				if current != nil {
					out = append(out, *current)
				}
				name := strings.TrimSpace(strings.TrimSuffix(line, "{"))
				current = &Site{Name: name, Listen: []string{}, Upstream: []string{}, Source: source}
			}
			depth++
			continue
		}
		if current == nil {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[0] == "reverse_proxy" || fields[0] == "proxy") {
			current.Upstream = append(current.Upstream, fields[1])
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
}
