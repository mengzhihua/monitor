// Package dnsd inventories the local DNS server, not client resolvers.
package dnsd

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type Snapshot struct {
	Listening bool     `json:"listening"`
	Engine    string   `json:"engine,omitempty"`
	Zones     []string `json:"zones"`
	Reason    string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Listening: portListening(53), Zones: []string{}}
	if raw, err := os.ReadFile("/etc/bind/named.conf"); err == nil {
		out.Engine = "bind"
		out.Zones = append(out.Zones, parseNamed(string(raw))...)
	}
	if raw, err := os.ReadFile("/etc/bind/named.conf.local"); err == nil {
		if out.Engine == "" {
			out.Engine = "bind"
		}
		out.Zones = append(out.Zones, parseNamed(string(raw))...)
	}
	if _, err := os.Stat("/etc/unbound/unbound.conf"); err == nil && out.Engine == "" {
		out.Engine = "unbound"
	}
	if _, err := os.Stat("/etc/dnsmasq.conf"); err == nil && out.Engine == "" {
		out.Engine = "dnsmasq"
	}
	if !out.Listening && out.Engine == "" && len(out.Zones) == 0 {
		out.Reason = "未检测到本机 DNS 服务"
	}
	return out
}

func parseNamed(raw string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "//")[0])
		if !strings.HasPrefix(line, "zone ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		out = append(out, strings.Trim(fields[1], `"`))
	}
	return out
}

func portListening(port int) bool {
	return scanPorts("/proc/net/udp", port) || scanPorts("/proc/net/udp6", port) || scanPorts("/proc/net/tcp", port) || scanPorts("/proc/net/tcp6", port)
}

func scanPorts(path string, port int) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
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
	return false
}
