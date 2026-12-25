// Package avahi inventories local Bonjour/Avahi service files.
package avahi

import (
	"os"
	"path/filepath"
	"strings"
)

type Service struct {
	Name string `json:"name"`
	File string `json:"file"`
}

type Snapshot struct {
	Enabled  bool      `json:"enabled"`
	Services []Service `json:"services"`
	Reason   string    `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Services: []Service{}}
	if _, err := os.Stat("/etc/avahi/avahi-daemon.conf"); err == nil {
		out.Enabled = true
	}
	entries, err := os.ReadDir("/etc/avahi/services")
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".service") {
				continue
			}
			out.Services = append(out.Services, Service{Name: strings.TrimSuffix(entry.Name(), ".service"), File: filepath.Join("/etc/avahi/services", entry.Name())})
		}
	}
	if !out.Enabled && len(out.Services) == 0 {
		out.Reason = "未找到 Avahi 配置"
	}
	return out
}
