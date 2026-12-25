// Package dlnainv inventories the local DLNA media server.
package dlnainv

import (
	"os"
	"strconv"
	"strings"
)

type Snapshot struct {
	Listening bool     `json:"listening"`
	Name      string   `json:"name,omitempty"`
	Port      int      `json:"port"`
	MediaDirs []string `json:"media_dirs"`
	Reason    string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Port: 8200, MediaDirs: []string{}}
	for _, path := range []string{"/etc/minidlna.conf", "/etc/readymedia.conf"} {
		if raw, err := os.ReadFile(path); err == nil {
			name, port, dirs := parseMiniDLNA(string(raw))
			if name != "" {
				out.Name = name
			}
			if port > 0 {
				out.Port = port
			}
			out.MediaDirs = append(out.MediaDirs, dirs...)
			break
		}
	}
	out.Listening = tcpListening(out.Port)
	if !out.Listening && out.Name == "" && len(out.MediaDirs) == 0 {
		out.Reason = "未检测到本机 DLNA 服务"
	}
	return out
}

func parseMiniDLNA(raw string) (string, int, []string) {
	name := ""
	port := 0
	dirs := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "friendly_name":
			name = value
		case "port":
			if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
				port = parsed
			}
		case "media_dir":
			if value != "" {
				dirs = append(dirs, value)
			}
		}
	}
	return name, port, dirs
}
