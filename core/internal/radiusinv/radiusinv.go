// Package radiusinv inventories local RADIUS clients without secrets.
package radiusinv

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type Client struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
}

type Snapshot struct {
	ListeningAuth bool     `json:"listening_auth"`
	ListeningAcct bool     `json:"listening_acct"`
	Clients       []Client `json:"clients"`
	Reason        string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		ListeningAuth: udpListening(1812),
		ListeningAcct: udpListening(1813),
		Clients:       []Client{},
	}
	for _, path := range []string{"/etc/freeradius/3.0/clients.conf", "/etc/freeradius/clients.conf"} {
		if raw, err := os.ReadFile(path); err == nil {
			out.Clients = parseClients(string(raw))
			break
		}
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
		if strings.EqualFold(strings.TrimSpace(key), "ipaddr") || strings.EqualFold(strings.TrimSpace(key), "ipv4addr") {
			current.Address = strings.TrimSpace(value)
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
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
