// Package avinv inventories the local ClamAV service without scan results.
package avinv

import (
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Snapshot struct {
	Listening     bool   `json:"listening"`
	Socket        string `json:"socket,omitempty"`
	Port          int    `json:"port,omitempty"`
	DatabaseDir   string `json:"database_dir,omitempty"`
	SignatureTime int64  `json:"signature_time,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{}
	if raw, err := os.ReadFile("/etc/clamav/clamd.conf"); err == nil {
		parseClamd(string(raw), &out)
	}
	if raw, err := os.ReadFile("/etc/clamav/freshclam.conf"); err == nil {
		if dir := parseFreshclamDir(string(raw)); dir != "" {
			out.DatabaseDir = dir
		}
	}
	if out.DatabaseDir == "" {
		out.DatabaseDir = firstExisting([]string{"/var/lib/clamav", "/usr/local/share/clamav"})
	}
	if out.DatabaseDir != "" {
		out.SignatureTime = newestSignature(out.DatabaseDir)
	}
	if out.Socket != "" && unixListening(out.Socket) {
		out.Listening = true
	}
	if out.Port > 0 && tcpListening(out.Port) {
		out.Listening = true
	}
	if !out.Listening && out.Socket == "" && out.Port == 0 && out.SignatureTime == 0 {
		out.Reason = "未检测到本机杀毒服务"
	}
	return out
}

func parseClamd(raw string, out *Snapshot) {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "localsocket":
			out.Socket = fields[1]
		case "tcpsocket":
			if port, err := strconv.Atoi(fields[1]); err == nil && port > 0 {
				out.Port = port
			}
		}
	}
}

func parseFreshclamDir(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.EqualFold(fields[0], "DatabaseDirectory") {
			return fields[1]
		}
	}
	return ""
}

func newestSignature(dir string) int64 {
	var newest time.Time
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if !strings.HasSuffix(name, ".cvd") && !strings.HasSuffix(name, ".cld") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	if newest.IsZero() {
		return 0
	}
	return newest.Unix()
}

func unixListening(path string) bool {
	conn, err := net.DialTimeout("unix", path, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func firstExisting(paths []string) string {
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path
		}
	}
	return ""
}
