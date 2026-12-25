// Package telnetinv inventories the local Telnet service.
package telnetinv

import (
	"os"
	"strings"
)

type Snapshot struct {
	Listening bool   `json:"listening"`
	Port      int    `json:"port"`
	Engine    string `json:"engine,omitempty"`
	Enabled   bool   `json:"enabled"`
	Reason    string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Port: 23}
	if raw, err := os.ReadFile("/etc/xinetd.d/telnet"); err == nil {
		out.Engine = "xinetd"
		out.Enabled = parseXinetdEnabled(string(raw))
	} else if raw, err := os.ReadFile("/etc/inetd.conf"); err == nil {
		if enabled, ok := parseInetd(string(raw)); ok {
			out.Engine = "inetd"
			out.Enabled = enabled
		}
	}
	out.Listening = tcpListening(out.Port)
	if out.Listening {
		out.Enabled = true
	}
	if !out.Listening && out.Engine == "" {
		out.Reason = "未检测到本机 Telnet 服务"
	}
	return out
}

func parseXinetdEnabled(raw string) bool {
	enabled := true
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "disable") {
			enabled = !yes(value)
		}
	}
	return enabled
}

func parseInetd(raw string) (bool, bool) {
	found := false
	enabled := false
	for _, line := range strings.Split(raw, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		disabled := strings.HasPrefix(trim, "#")
		fields := strings.Fields(strings.TrimPrefix(trim, "#"))
		if len(fields) == 0 {
			continue
		}
		name := strings.ToLower(fields[0])
		if name != "telnet" && !strings.HasPrefix(name, "telnet") {
			continue
		}
		found = true
		if !disabled {
			enabled = true
		}
	}
	return enabled, found
}

func yes(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "on", "1":
		return true
	default:
		return false
	}
}
