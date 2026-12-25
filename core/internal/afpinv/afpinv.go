// Package afpinv inventories local AFP shares.
package afpinv

import (
	"bufio"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Share struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

type Snapshot struct {
	Listening bool    `json:"listening"`
	Shares    []Share `json:"shares"`
	Reason    string  `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Listening: tcpListening(548), Shares: []Share{}}
	if raw, err := os.ReadFile("/etc/netatalk/afp.conf"); err == nil {
		out.Shares = parseAFP(string(raw))
	} else if raw, err := os.ReadFile("/etc/afp.conf"); err == nil {
		out.Shares = parseAFP(string(raw))
	}
	if !out.Listening && len(out.Shares) == 0 {
		out.Reason = "未检测到本机 AFP 服务"
	}
	return out
}

func parseAFP(raw string) []Share {
	out := make([]Share, 0)
	var current *Share
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if current != nil {
				out = append(out, *current)
			}
			name := strings.TrimSpace(line[1 : len(line)-1])
			current = nil
			if name != "" && !strings.EqualFold(name, "Global") {
				current = &Share{Name: name}
			}
			continue
		}
		if current == nil {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "path") {
			current.Path = strings.TrimSpace(value)
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
}

func tcpListening(port int) bool {
	if _, err := os.Stat("/proc/net/tcp"); err == nil {
		return procTCPListening(port)
	}
	return dialLocal(port)
}

func procTCPListening(port int) bool {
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

func dialLocal(port int) bool {
	for _, host := range localListenHosts() {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 200*time.Millisecond)
		if err != nil {
			continue
		}
		_ = conn.Close()
		return true
	}
	return false
}

func localListenHosts() []string {
	hosts := []string{"127.0.0.1", "::1"}
	seen := map[string]bool{"127.0.0.1": true, "::1": true}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return hosts
	}
	for _, addr := range addrs {
		var ip net.IP
		switch value := addr.(type) {
		case *net.IPNet:
			ip = value.IP
		case *net.IPAddr:
			ip = value.IP
		}
		if ip == nil || ip.IsUnspecified() {
			continue
		}
		host := ip.String()
		if seen[host] {
			continue
		}
		seen[host] = true
		hosts = append(hosts, host)
	}
	return hosts
}
