// Package advisor reports a read-only local security overview.
package advisor

import (
	"bufio"
	"encoding/hex"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Listener struct {
	Address string `json:"address"`
	Port    int    `json:"port"`
}

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type Snapshot struct {
	Listeners []Listener `json:"listeners"`
	Checks    []Check    `json:"checks"`
}

func Inspect() Snapshot {
	return Snapshot{
		Listeners: listeners(),
		Checks:    []Check{sshCheck(), firewallCheck()},
	}
}

func listeners() []Listener {
	out := make([]Listener, 0)
	seen := map[string]bool{}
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
			addr, port, ok := parseHexAddr(fields[1], strings.Contains(path, "tcp6"))
			if !ok {
				continue
			}
			key := addr + ":" + strconv.Itoa(port)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, Listener{Address: addr, Port: port})
			if len(out) >= 64 {
				return out
			}
		}
	}
	return out
}

func parseHexAddr(raw string, v6 bool) (string, int, bool) {
	host, portHex, ok := strings.Cut(raw, ":")
	if !ok {
		return "", 0, false
	}
	port, err := strconv.ParseInt(portHex, 16, 32)
	if err != nil {
		return "", 0, false
	}
	b, err := hex.DecodeString(host)
	if err != nil {
		return "", 0, false
	}
	if v6 {
		if len(b) != 16 {
			return "", 0, false
		}
		for i := 0; i < 16; i += 4 {
			b[i], b[i+3] = b[i+3], b[i]
			b[i+1], b[i+2] = b[i+2], b[i+1]
		}
		return net.IP(b).String(), int(port), true
	}
	if len(b) != 4 {
		return "", 0, false
	}
	return net.IPv4(b[3], b[2], b[1], b[0]).String(), int(port), true
}

func sshCheck() Check {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:22", 200*time.Millisecond)
	if err != nil {
		return Check{Name: "ssh", Status: "closed", Detail: "本机 22 端口未监听"}
	}
	_ = conn.Close()
	return Check{Name: "ssh", Status: "listening", Detail: "本机 22 端口正在监听"}
}

func firewallCheck() Check {
	if out, err := run("ufw", "status"); err == nil {
		text := strings.TrimSpace(string(out))
		status := "unknown"
		if strings.Contains(strings.ToLower(text), "inactive") {
			status = "inactive"
		} else if strings.Contains(strings.ToLower(text), "active") {
			status = "active"
		}
		return Check{Name: "firewall", Status: status, Detail: firstLine(text)}
	}
	if out, err := run("firewall-cmd", "--state"); err == nil {
		return Check{Name: "firewall", Status: strings.TrimSpace(string(out)), Detail: "firewalld"}
	}
	return Check{Name: "firewall", Status: "unavailable", Detail: "未找到 ufw 或 firewalld"}
}

func run(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	done := make(chan struct{})
	var out []byte
	var err error
	go func() {
		out, err = cmd.CombinedOutput()
		close(done)
	}()
	select {
	case <-done:
		return out, err
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		return nil, os.ErrDeadlineExceeded
	}
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}
