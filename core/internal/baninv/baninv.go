// Package baninv inventories local fail2ban jails without action secrets.
package baninv

import (
	"os"
	"path/filepath"
	"sort"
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

type parsedJail struct {
	Jail
	enabledSet bool
}

func Inspect() Snapshot {
	return loadJails("/etc/fail2ban")
}

func loadJails(root string) Snapshot {
	out := Snapshot{Jails: []Jail{}}
	seen := map[string]int{}
	parsed := make([]parsedJail, 0)
	var defaultEnabled *bool
	for _, path := range configFiles(root) {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		out.Available = true
		jails, fileDefault := parseJails(string(raw), path)
		if fileDefault != nil {
			defaultEnabled = fileDefault
		}
		for _, jail := range jails {
			if !jail.enabledSet && defaultEnabled != nil {
				jail.Enabled = *defaultEnabled
			}
			if index, ok := seen[jail.Name]; ok {
				parsed[index] = mergeJail(parsed[index], jail)
				out.Jails[index] = parsed[index].Jail
				continue
			}
			seen[jail.Name] = len(parsed)
			parsed = append(parsed, jail)
			out.Jails = append(out.Jails, jail.Jail)
		}
	}
	if !out.Available {
		out.Reason = "未找到 fail2ban 配置"
	}
	return out
}

func configFiles(root string) []string {
	files := make([]string, 0)
	if path := filepath.Join(root, "jail.conf"); fileExists(path) {
		files = append(files, path)
	}
	files = append(files, jailDirFiles(root, ".conf")...)
	if path := filepath.Join(root, "jail.local"); fileExists(path) {
		files = append(files, path)
	}
	files = append(files, jailDirFiles(root, ".local")...)
	return files
}

func jailDirFiles(root, suffix string) []string {
	dir := filepath.Join(root, "jail.d")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, suffix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, filepath.Join(dir, name))
	}
	return out
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func mergeJail(existing, next parsedJail) parsedJail {
	merged := existing
	merged.Source = next.Source
	if next.enabledSet {
		merged.Enabled = next.Enabled
		merged.enabledSet = true
		return merged
	}
	if !merged.enabledSet {
		merged.Enabled = next.Enabled
	}
	return merged
}

func parseJails(raw, source string) ([]parsedJail, *bool) {
	out := make([]parsedJail, 0)
	var current *parsedJail
	var defaultEnabled *bool
	inDefault := false
	flush := func() {
		if current == nil {
			return
		}
		out = append(out, *current)
		current = nil
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			name := strings.TrimSpace(line[1 : len(line)-1])
			inDefault = strings.EqualFold(name, "DEFAULT")
			if name != "" && !inDefault && !strings.EqualFold(name, "INCLUDES") {
				current = &parsedJail{Jail: Jail{Name: name, Source: source}}
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "enabled") {
			continue
		}
		enabled := truthy(value)
		if inDefault {
			defaultEnabled = &enabled
			continue
		}
		if current == nil {
			continue
		}
		current.Enabled = enabled
		current.enabledSet = true
	}
	flush()
	return out, defaultEnabled
}

func truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
