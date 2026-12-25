// Package radiusinv inventories local RADIUS clients without secrets.
package radiusinv

import (
	"bufio"
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	psnet "github.com/shirou/gopsutil/v4/net"
)

type Client struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
}

type Snapshot struct {
	ListeningAuth   bool     `json:"listening_auth"`
	ListeningAcct   bool     `json:"listening_acct"`
	ListenAvailable bool     `json:"listen_available"`
	Clients         []Client `json:"clients"`
	Reason          string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	auth, authOK := udpListenState(1812)
	acct, acctOK := udpListenState(1813)
	out := Snapshot{
		ListeningAuth:   auth,
		ListeningAcct:   acct,
		ListenAvailable: authOK && acctOK,
		Clients:         []Client{},
	}
	for _, path := range []string{"/etc/freeradius/3.0/clients.conf", "/etc/freeradius/clients.conf"} {
		if raw, err := os.ReadFile(path); err == nil {
			out.Clients = parseClients(string(raw))
			break
		}
	}
	if !out.ListenAvailable {
		out.Reason = "当前平台无法读取 UDP 监听状态"
		return out
	}
	if !out.ListeningAuth && !out.ListeningAcct && len(out.Clients) == 0 {
		out.Reason = "未检测到本机 RADIUS 服务"
	}
	return out
}

func parseClients(raw string) []Client {
	out := make([]Client, 0)
	var current *Client
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "client ") {
			if current != nil {
				out = append(out, *current)
			}
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line[7:]), "{"))
			current = &Client{Name: name}
			continue
		}
		if current == nil {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "ipaddr", "ipv4addr", "ipv6addr":
			if current.Address == "" {
				current.Address = strings.Trim(strings.TrimSpace(value), `"'`)
			}
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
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
