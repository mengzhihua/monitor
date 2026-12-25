// Package ddns inventories local DDNS client configuration without secrets.
package ddns

import (
	"os"
	"strings"
)

type Client struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Provider string   `json:"provider,omitempty"`
	Hosts    []string `json:"hosts"`
}

type Snapshot struct {
	Clients []Client `json:"clients"`
	Reason  string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Clients: []Client{}}
	for _, item := range []struct{ name, path string }{
		{"ddclient", "/etc/ddclient.conf"},
		{"ddclient", "/etc/ddclient/ddclient.conf"},
		{"inadyn", "/etc/inadyn.conf"},
	} {
		raw, err := os.ReadFile(item.path)
		if err != nil {
			continue
		}
		client := parse(item.name, item.path, string(raw))
		out.Clients = append(out.Clients, client)
	}
	if len(out.Clients) == 0 {
		out.Reason = "未找到 ddclient 或 inadyn 配置"
	}
	return out
}

func parse(name, path, raw string) Client {
	client := Client{Name: name, Path: path, Hosts: []string{}}
	seen := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := splitKV(line)
		if !ok || secret(key) {
			continue
		}
		switch strings.ToLower(key) {
		case "protocol", "provider":
			if client.Provider == "" {
				client.Provider = value
			}
		case "server":
			if client.Provider == "" {
				client.Provider = value
			}
		case "login", "hostname", "host", "alias":
			for _, host := range strings.Split(value, ",") {
				host = strings.TrimSpace(host)
				if host != "" && !seen[host] {
					seen[host] = true
					client.Hosts = append(client.Hosts, host)
				}
			}
		}
	}
	return client
}

func splitKV(line string) (string, string, bool) {
	if key, value, ok := strings.Cut(line, "="); ok {
		return strings.TrimSpace(key), strings.Trim(strings.TrimSpace(value), `"'`), true
	}
	fields := strings.Fields(line)
	if len(fields) >= 2 {
		return fields[0], strings.Trim(fields[1], `"'`), true
	}
	return "", "", false
}

func secret(key string) bool {
	key = strings.ToLower(key)
	return strings.Contains(key, "password") || strings.Contains(key, "passwd") || strings.Contains(key, "secret") || strings.Contains(key, "token") || strings.Contains(key, "apikey") || strings.Contains(key, "api-key")
}
