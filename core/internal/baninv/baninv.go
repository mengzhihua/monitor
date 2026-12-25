// Package baninv inventories local fail2ban jails without action secrets.
package baninv

import (
	"os"
	"path/filepath"
	"strings"
)

type Jail struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Source  string `json:"source,omitempty"`
}

type Snapshot struct {
	Available bool   `json:"available"`
	Jails     []Jail `json:"jails"`
	Reason    string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Jails: []Jail{}}
	files := []string{"/etc/fail2ban/jail.conf", "/etc/fail2ban/jail.local"}
	if entries, err := os.ReadDir("/etc/fail2ban/jail.d"); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if strings.HasSuffix(name, ".conf") || strings.HasSuffix(name, ".local") {
				files = append(files, filepath.Join("/etc/fail2ban/jail.d", name))
			}
		}
	}
	seen := map[string]int{}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		out.Available = true
		for _, jail := range parseJails(string(raw), path) {
			if index, ok := seen[jail.Name]; ok {
				out.Jails[index] = jail
				continue
			}
			seen[jail.Name] = len(out.Jails)
			out.Jails = append(out.Jails, jail)
		}
	}
	if !out.Available {
		out.Reason = "未找到 fail2ban 配置"
	}
	return out
}

func parseJails(raw, source string) []Jail {
	out := make([]Jail, 0)
	var current *Jail
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if current != nil {
				out = append(out, *current)
			}
			name := strings.TrimSpace(line[1 : len(line)-1])
			current = nil
			if name != "" && !strings.EqualFold(name, "DEFAULT") && !strings.EqualFold(name, "INCLUDES") {
				current = &Jail{Name: name, Source: source}
			}
			continue
		}
		if current == nil {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "enabled") {
			current.Enabled = truthy(value)
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
}

func truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
