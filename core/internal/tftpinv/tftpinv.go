// Package tftpinv inventories the local TFTP server.
package tftpinv

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type Snapshot struct {
	Listening bool   `json:"listening"`
	Root      string `json:"root,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Listening: udpListening(69)}
	if raw, err := os.ReadFile("/etc/default/tftpd-hpa"); err == nil {
		out.Root = parseTFTPD(string(raw))
	}
	if out.Root == "" {
		if raw, err := os.ReadFile("/etc/xinetd.d/tftp"); err == nil {
			out.Root = parseXinetd(string(raw))
		}
	}
	if !out.Listening && out.Root == "" {
		out.Reason = "未检测到本机 TFTP 服务"
	}
	return out
}

func parseTFTPD(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "TFTP_DIRECTORY") {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return ""
}

func parseXinetd(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "server_args") {
			continue
		}
		fields := strings.Fields(line)
		for i, field := range fields {
			if field == "-s" && i+1 < len(fields) {
				return fields[i+1]
			}
			if strings.HasPrefix(field, "/") {
				return field
			}
		}
	}
	return ""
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
