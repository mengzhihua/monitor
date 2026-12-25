// Package tftpinv inventories the local TFTP server.
package tftpinv

import (
	"bufio"
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	psnet "github.com/shirou/gopsutil/v4/net"
)

type Snapshot struct {
	Listening       bool   `json:"listening"`
	ListenAvailable bool   `json:"listen_available"`
	Root            string `json:"root,omitempty"`
	Reason          string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	listening, available := udpListenState(69)
	out := Snapshot{Listening: listening, ListenAvailable: available}
	if raw, err := os.ReadFile("/etc/default/tftpd-hpa"); err == nil {
		out.Root = parseTFTPD(string(raw))
	}
	if out.Root == "" {
		if raw, err := os.ReadFile("/etc/xinetd.d/tftp"); err == nil {
			out.Root = parseXinetd(string(raw))
		}
	}
	if !out.ListenAvailable {
		out.Reason = "当前平台无法读取 UDP 监听状态"
		return out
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

var procUDPPaths = []string{"/proc/net/udp", "/proc/net/udp6"}

func udpListenState(port int) (listening bool, available bool) {
	sawProc := false
	for _, path := range procUDPPaths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		sawProc = true
		if procUDPHasPort(raw, port) {
			return true, true
		}
	}
	if sawProc {
		return false, true
	}
	return gopsutilUDPListening(port)
}

func procUDPHasPort(raw []byte, port int) bool {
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
	return false
}

func gopsutilUDPListening(port int) (bool, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := psnet.ConnectionsWithContext(ctx, "udp")
	if err != nil {
		return false, false
	}
	for _, row := range rows {
		if int(row.Laddr.Port) == port {
			return true, true
		}
	}
	return false, true
}
