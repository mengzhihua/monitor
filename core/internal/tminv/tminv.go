// Package tminv inventories local Time Machine targets without credentials.
package tminv

import (
	"os"
	"strings"
)

type Target struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Path     string `json:"path,omitempty"`
}

type Snapshot struct {
	Enabled      bool     `json:"enabled"`
	AFPListening bool     `json:"afp_listening"`
	SMBListening bool     `json:"smb_listening"`
	Targets      []Target `json:"targets"`
	Reason       string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		AFPListening: tcpListening(548),
		SMBListening: tcpListening(445),
		Targets:      []Target{},
	}
	if raw := readFirst("/etc/netatalk/afp.conf", "/etc/afp.conf"); raw != "" {
		targets, enabled := parseAFP(raw)
		out.Targets = append(out.Targets, targets...)
		out.Enabled = out.Enabled || enabled
	}
	if raw := readFirst("/etc/samba/smb.conf", "/etc/smb.conf"); raw != "" {
		targets, enabled := parseSMB(raw)
		out.Targets = append(out.Targets, targets...)
		out.Enabled = out.Enabled || enabled
	}
	if len(out.Targets) > 0 {
		out.Enabled = true
	}
	if !out.Enabled && !out.AFPListening && !out.SMBListening {
		out.Reason = "未检测到本机时间机器目标"
	}
	return out
}

func parseAFP(raw string) ([]Target, bool) {
	out := make([]Target, 0)
	section := ""
	path := ""
	enabled := false
	global := false
	flush := func() {
		if section != "" && !strings.EqualFold(section, "Global") && enabled {
			out = append(out, Target{Name: section, Protocol: "afp", Path: path})
		}
		path = ""
		enabled = false
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if strings.Contains(key, "password") {
			continue
		}
		if strings.EqualFold(section, "Global") && key == "time machine" {
			global = yes(value)
			continue
		}
		if key == "path" {
			path = value
		}
		if key == "time machine" {
			enabled = yes(value)
		}
	}
	flush()
	return out, global || len(out) > 0
}

func parseSMB(raw string) ([]Target, bool) {
	out := make([]Target, 0)
	section := ""
	path := ""
	enabled := false
	global := false
	flush := func() {
		if section != "" && !strings.EqualFold(section, "global") && !strings.EqualFold(section, "homes") && !strings.EqualFold(section, "printers") && enabled {
			out = append(out, Target{Name: section, Protocol: "smb", Path: path})
		}
		path = ""
		enabled = false
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if strings.Contains(key, "password") {
			continue
		}
		if strings.EqualFold(section, "global") && (key == "fruit:time machine" || key == "fruit:time machine max size") {
			if key == "fruit:time machine" {
				global = yes(value)
			}
			continue
		}
		if key == "path" {
			path = value
		}
		if key == "fruit:time machine" {
			enabled = yes(value)
		}
	}
	flush()
	return out, global || len(out) > 0
}

func yes(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "on", "1":
		return true
	default:
		return false
	}
}

func readFirst(paths ...string) string {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err == nil {
			return string(raw)
		}
	}
	return ""
}
