// Package webinv inventories local web hosting sites without private keys.
package webinv

import (
	"os"
	"path/filepath"
	"strings"
)

type Site struct {
	Name   string   `json:"name"`
	Listen []string `json:"listen"`
	Root   string   `json:"root,omitempty"`
	Engine string   `json:"engine"`
}

type Snapshot struct {
	ListeningHTTP  bool     `json:"listening_http"`
	ListeningHTTPS bool     `json:"listening_https"`
	Sites          []Site   `json:"sites"`
	PHPSockets     []string `json:"php_sockets"`
	Reason         string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		ListeningHTTP:  tcpListening(80),
		ListeningHTTPS: tcpListening(443),
		Sites:          []Site{},
		PHPSockets:     []string{},
	}
	for _, dir := range []string{"/etc/nginx/sites-enabled", "/etc/nginx/conf.d"} {
		out.Sites = append(out.Sites, scanNginxDir(dir)...)
	}
	for _, dir := range []string{"/etc/apache2/sites-enabled", "/etc/httpd/conf.d"} {
		out.Sites = append(out.Sites, scanApacheDir(dir)...)
	}
	out.PHPSockets = phpSockets()
	if !out.ListeningHTTP && !out.ListeningHTTPS && len(out.Sites) == 0 && len(out.PHPSockets) == 0 {
		out.Reason = "未检测到本机网站服务"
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
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		out = append(out, parseNginx(string(raw))...)
	}
	return out
}

func parseNginx(raw string) []Site {
	out := make([]Site, 0)
	var current *Site
	depth := 0
	serverDepth := 0
	locationRoot := ""
	pendingServer := false
	inComment := false
	var token strings.Builder

	flush := func() {
		if current == nil {
			return
		}
		if current.Root == "" {
			current.Root = locationRoot
		}
		out = append(out, *current)
		current = nil
		locationRoot = ""
		serverDepth = 0
	}
	apply := func(text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		fields := strings.Fields(strings.TrimSuffix(text, ";"))
		if len(fields) == 0 {
			return
		}
		key := strings.ToLower(fields[0])
		if key == "server" && current == nil {
			pendingServer = true
			return
		}
		if current == nil || len(fields) < 2 || secretKey(key) {
			return
		}
		switch key {
		case "server_name":
			if depth == serverDepth {
				current.Name = strings.Join(fields[1:], " ")
			}
		case "listen":
			if depth == serverDepth {
				current.Listen = append(current.Listen, fields[1])
			}
		case "root":
			root := strings.Trim(fields[1], `"'`)
			if depth == serverDepth {
				current.Root = root
			} else if locationRoot == "" {
				locationRoot = root
			}
		}
	}

	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inComment {
			if c == '\n' {
				inComment = false
			}
			continue
		}
		switch c {
		case '#':
			apply(token.String())
			token.Reset()
			inComment = true
		case '{':
			apply(token.String())
			token.Reset()
			depth++
			if pendingServer && current == nil {
				current = &Site{Listen: []string{}, Engine: "nginx"}
				serverDepth = depth
				locationRoot = ""
				pendingServer = false
			}
		case '}':
			apply(token.String())
			token.Reset()
			if current != nil && depth == serverDepth {
				flush()
			}
			if depth > 0 {
				depth--
			}
			pendingServer = false
		case ';':
			token.WriteByte(c)
			apply(token.String())
			token.Reset()
		default:
			token.WriteByte(c)
		}
	}
	apply(token.String())
	flush()
	return out
}

func scanApacheDir(dir string) []Site {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]Site, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		out = append(out, parseApache(string(raw))...)
	}
	return out
}

func parseApache(raw string) []Site {
	out := make([]Site, 0)
	var current *Site
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "<virtualhost") {
			if current != nil {
				out = append(out, *current)
			}
			current = &Site{Listen: parseVirtualHostListen(line), Engine: "apache"}
			continue
		}
		if strings.HasPrefix(lower, "</virtualhost") {
			if current != nil {
				out = append(out, *current)
				current = nil
			}
			continue
		}
		if current == nil {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		if secretKey(key) {
			continue
		}
		switch key {
		case "servername":
			current.Name = fields[1]
		case "documentroot":
			current.Root = strings.Trim(fields[1], `"`)
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
}

func parseVirtualHostListen(line string) []string {
	lower := strings.ToLower(line)
	start := strings.Index(lower, "<virtualhost")
	if start < 0 {
		return []string{}
	}
	rest := line[start+len("<virtualhost"):]
	if i := strings.Index(rest, ">"); i >= 0 {
		rest = rest[:i]
	}
	out := make([]string, 0)
	for _, field := range strings.Fields(rest) {
		field = strings.Trim(field, `"'`)
		if field != "" {
			out = append(out, field)
		}
	}
	return out
}

func phpSockets() []string {
	out := make([]string, 0)
	matches, _ := filepath.Glob("/etc/php/*/fpm/pool.d/*.conf")
	matches = append(matches, glob("/etc/php-fpm.d/*.conf")...)
	seen := map[string]bool{}
	for _, path := range matches {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(key), "listen") {
				continue
			}
			value = strings.TrimSpace(value)
			if value == "" || seen[value] {
				continue
			}
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func glob(pattern string) []string {
	matches, _ := filepath.Glob(pattern)
	return matches
}

func secretKey(key string) bool {
	return strings.Contains(key, "password") || strings.Contains(key, "ssl_certificate_key") || strings.Contains(key, "sslcertificatekeyfile")
}
