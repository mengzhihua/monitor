// Package webdavinv inventories the local WebDAV service without credentials.
package webdavinv

import (
	"os"
	"path/filepath"
	"strings"
)

type Snapshot struct {
	ListeningHTTP  bool     `json:"listening_http"`
	ListeningHTTPS bool     `json:"listening_https"`
	HTTPPort       int      `json:"http_port"`
	HTTPSPort      int      `json:"https_port"`
	Engine         string   `json:"engine,omitempty"`
	Roots          []string `json:"roots"`
	Reason         string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{HTTPPort: 5005, HTTPSPort: 5006, Roots: []string{}}
	if apacheEnabled() {
		out.Engine = "apache"
		out.Roots = append(out.Roots, scanApacheRoots()...)
	}
	if nginxEnabled() {
		if out.Engine == "" {
			out.Engine = "nginx"
		}
		out.Roots = append(out.Roots, scanNginxRoots()...)
	}
	out.Roots = unique(out.Roots)
	out.ListeningHTTP = tcpListening(out.HTTPPort)
	out.ListeningHTTPS = tcpListening(out.HTTPSPort)
	if !out.ListeningHTTP && !out.ListeningHTTPS && out.Engine == "" && len(out.Roots) == 0 {
		out.Reason = "未检测到本机 WebDAV 服务"
	}
	return out
}

func apacheEnabled() bool {
	for _, path := range []string{
		"/etc/apache2/mods-enabled/dav.load",
		"/etc/apache2/mods-enabled/dav_fs.load",
		"/etc/httpd/conf.modules.d/00-dav.conf",
	} {
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return scanContains([]string{"/etc/apache2", "/etc/httpd"}, "dav on")
}

func nginxEnabled() bool {
	return scanContains([]string{"/etc/nginx"}, "dav_methods")
}

func scanApacheRoots() []string {
	return scanRoots([]string{"/etc/apache2", "/etc/httpd"}, parseApacheRoot)
}

func scanNginxRoots() []string {
	return scanRoots([]string{"/etc/nginx"}, parseNginxRoot)
}

func scanContains(dirs []string, needle string) bool {
	found := false
	walkConfigs(dirs, func(_, raw string) {
		if strings.Contains(strings.ToLower(raw), needle) {
			found = true
		}
	})
	return found
}

func scanRoots(dirs []string, parse func(string) []string) []string {
	out := make([]string, 0)
	walkConfigs(dirs, func(_, raw string) {
		out = append(out, parse(raw)...)
	})
	return out
}

func walkConfigs(dirs []string, visit func(path, raw string)) {
	for _, dir := range dirs {
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			name := strings.ToLower(info.Name())
			if !strings.HasSuffix(name, ".conf") && !strings.Contains(path, "sites-enabled") && !strings.Contains(path, "conf-enabled") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			visit(path, string(raw))
			return nil
		})
	}
}

func parseApacheRoot(raw string) []string {
	out := make([]string, 0)
	dav := false
	alias := ""
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "alias":
			if len(fields) >= 3 {
				alias = strings.Trim(fields[2], `"'`)
			}
		case "dav":
			if len(fields) >= 2 && strings.EqualFold(fields[1], "on") {
				dav = true
			}
		}
	}
	if dav && alias != "" {
		out = append(out, alias)
	}
	return out
}

func parseNginxRoot(raw string) []string {
	out := make([]string, 0)
	dav := false
	root := ""
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		fields := strings.Fields(strings.TrimSuffix(line, ";"))
		if len(fields) == 0 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "dav_methods":
			dav = true
		case "root", "alias":
			if len(fields) >= 2 {
				root = strings.Trim(fields[1], `"'`)
			}
		}
	}
	if dav && root != "" {
		out = append(out, root)
	}
	return out
}

func unique(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
