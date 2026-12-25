// Package sysloginv inventories the local syslog server.
package sysloginv

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Snapshot struct {
	ListeningUDP bool     `json:"listening_udp"`
	ListeningTCP bool     `json:"listening_tcp"`
	Engine       string   `json:"engine,omitempty"`
	Forwards     []string `json:"forwards"`
	Reason       string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		ListeningUDP: udpListening(514),
		ListeningTCP: tcpListening(514),
		Forwards:     []string{},
	}
	if raw, err := os.ReadFile("/etc/rsyslog.conf"); err == nil {
		out.Engine = "rsyslog"
		out.Forwards = append(out.Forwards, parseRsyslog(string(raw))...)
	}
	if entries, err := os.ReadDir("/etc/rsyslog.d"); err == nil {
		if out.Engine == "" {
			out.Engine = "rsyslog"
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".conf") {
				continue
			}
			if raw, err := os.ReadFile(filepath.Join("/etc/rsyslog.d", entry.Name())); err == nil {
				out.Forwards = append(out.Forwards, parseRsyslog(string(raw))...)
			}
		}
	}
	if _, err := os.Stat("/etc/syslog-ng/syslog-ng.conf"); err == nil && out.Engine == "" {
		out.Engine = "syslog-ng"
	}
	out.Forwards = unique(out.Forwards)
	if !out.ListeningUDP && !out.ListeningTCP && out.Engine == "" {
		out.Reason = "未检测到本机 syslog 服务"
	}
	return out
}

func parseRsyslog(raw string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, "@@"); i >= 0 {
			out = append(out, strings.TrimSpace(line[i+2:]))
			continue
		}
		if i := strings.Index(line, "@"); i >= 0 && !strings.Contains(line[:i], "@") {
			target := strings.TrimSpace(line[i+1:])
			if target != "" && !strings.HasPrefix(target, "(") {
				out = append(out, target)
			}
		}
	}
	return out
}

func unique(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func tcpListening(port int) bool {
	if _, err := os.Stat("/proc/net/tcp"); err != nil {
		return false
	}
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(strings.NewReader(string(raw)))
		if scanner.Scan() {
		}
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) < 4 || fields[3] != "0A" {
				continue
			}
			_, portHex, ok := strings.Cut(fields[1], ":")
			if !ok {
				continue
			}
			got, err := strconv.ParseInt(portHex, 16, 32)
			if err == nil && int(got) == port {
				return true
			}
		}
	}
	return false
}

func udpListening(port int) bool {
	for _, path := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(strings.NewReader(string(raw)))
		if scanner.Scan() {
		}
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) < 2 {
				continue
			}
			_, portHex, ok := strings.Cut(fields[1], ":")
			if !ok {
				continue
			}
			got, err := strconv.ParseInt(portHex, 16, 32)
			if err == nil && int(got) == port {
				return true
			}
		}
	}
	return false
}
