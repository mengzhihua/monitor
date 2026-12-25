// Package ftpinv inventories the local FTP server without credentials.
package ftpinv

import (
	"os"
	"strconv"
	"strings"
)

type Snapshot struct {
	Listening bool   `json:"listening"`
	Engine    string `json:"engine,omitempty"`
	Port      int    `json:"port"`
	Anonymous bool   `json:"anonymous"`
	TLS       bool   `json:"tls"`
	Root      string `json:"root,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Port: 21}
	if raw, err := os.ReadFile("/etc/vsftpd.conf"); err == nil {
		out.Engine = "vsftpd"
		parseVSFTPD(string(raw), &out)
	} else if raw, err := os.ReadFile("/etc/proftpd/proftpd.conf"); err == nil {
		out.Engine = "proftpd"
		parseProFTPD(string(raw), &out)
	} else if raw, err := os.ReadFile("/etc/proftpd.conf"); err == nil {
		out.Engine = "proftpd"
		parseProFTPD(string(raw), &out)
	}
	out.Listening = tcpListening(out.Port)
	if !out.Listening && out.Engine == "" {
		out.Reason = "未检测到本机 FTP 服务"
	}
	return out
}

func parseVSFTPD(raw string, out *Snapshot) {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "listen_port":
			if port, err := strconv.Atoi(value); err == nil && port > 0 {
				out.Port = port
			}
		case "anonymous_enable":
			out.Anonymous = yes(value)
		case "ssl_enable":
			out.TLS = yes(value)
		case "local_root", "anon_root":
			if out.Root == "" {
				out.Root = value
			}
		}
	}
}

func parseProFTPD(raw string, out *Snapshot) {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "port":
			if port, err := strconv.Atoi(fields[1]); err == nil && port > 0 {
				out.Port = port
			}
		case "defaultroot":
			out.Root = fields[1]
		case "<anonymous":
			out.Anonymous = true
		case "tlsengine":
			out.TLS = strings.EqualFold(fields[1], "on")
		}
	}
}

func yes(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "1", "on":
		return true
	default:
		return false
	}
}
