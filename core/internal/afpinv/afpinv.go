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
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
