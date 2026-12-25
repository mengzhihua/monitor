// Package ntpinv inventories the local NTP server, not client sync state.
package ntpinv

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type Snapshot struct {
	Listening bool     `json:"listening"`
	Engine    string   `json:"engine,omitempty"`
	Servers   []string `json:"servers"`
	Allow     []string `json:"allow"`
	Reason    string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Listening: udpListening(123), Servers: []string{}, Allow: []string{}}
	if raw, err := os.ReadFile("/etc/chrony/chrony.conf"); err == nil {
		out.Engine = "chrony"
		out.Servers, out.Allow = parseChrony(string(raw))
	} else if raw, err := os.ReadFile("/etc/chrony.conf"); err == nil {
		out.Engine = "chrony"
		out.Servers, out.Allow = parseChrony(string(raw))
	} else if raw, err := os.ReadFile("/etc/ntp.conf"); err == nil {
		out.Engine = "ntpd"
		out.Servers, out.Allow = parseNTPD(string(raw))
	}
	if !out.Listening && out.Engine == "" {
		out.Reason = "未检测到本机 NTP 服务"
	}
	return out
}

func parseChrony(raw string) ([]string, []string) {
	servers, allow := make([]string, 0), make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "server", "pool", "peer":
			servers = append(servers, fields[1])
		case "allow":
			allow = append(allow, fields[1])
		}
	}
	return servers, allow
}

func parseNTPD(raw string) ([]string, []string) {
	servers, allow := make([]string, 0), make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "server", "pool", "peer":
			servers = append(servers, fields[1])
		case "restrict":
			if len(fields) >= 2 && fields[1] != "default" && !strings.Contains(line, "noquery") {
				allow = append(allow, fields[1])
			}
		}
	}
	return servers, allow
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
