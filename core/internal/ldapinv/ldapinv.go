// Package ldapinv inventories the local LDAP directory without bind secrets.
package ldapinv

import (
	"bufio"
	"encoding/base64"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Snapshot struct {
	ListeningLDAP  bool     `json:"listening_ldap"`
	ListeningLDAPS bool     `json:"listening_ldaps"`
	Suffixes       []string `json:"suffixes"`
	Reason         string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		ListeningLDAP:  tcpListening(389),
		ListeningLDAPS: tcpListening(636),
		Suffixes:       []string{},
	}
	if raw, err := os.ReadFile("/etc/ldap/slapd.conf"); err == nil {
		out.Suffixes = append(out.Suffixes, parseSlapd(string(raw))...)
	}
	out.Suffixes = append(out.Suffixes, scanConfigDir("/etc/ldap/slapd.d")...)
	out.Suffixes = unique(out.Suffixes)
	if !out.ListeningLDAP && !out.ListeningLDAPS && len(out.Suffixes) == 0 {
		out.Reason = "未检测到本机 LDAP 服务"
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

func parseSlapd(raw string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(stripComment(line))
		if suffix, ok := slapdSuffix(line); ok {
			out = append(out, suffix)
		}
	}
	return out
}

func slapdSuffix(line string) (string, bool) {
	if len(line) < 7 || !strings.EqualFold(line[:6], "suffix") {
		return "", false
	}
	if line[6] != ' ' && line[6] != '\t' {
		return "", false
	}
	value := strings.TrimSpace(line[6:])
	if value == "" {
		return "", false
	}
	if strings.HasPrefix(value, `"`) {
		end := strings.Index(value[1:], `"`)
		if end < 0 {
			return "", false
		}
		return value[1 : 1+end], true
	}
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return "", false
	}
	return fields[0], true
}

func stripComment(line string) string {
	inQuote := false
	for i, r := range line {
		if r == '"' {
			inQuote = !inQuote
		}
		if r == '#' && !inQuote {
			return line[:i]
		}
	}
	return line
}

func scanConfigDir(dir string) []string {
	out := make([]string, 0)
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		out = append(out, parseLDIFSuffixes(string(raw))...)
		return nil
	})
	return out
}

func parseLDIFSuffixes(raw string) []string {
	out := make([]string, 0)
	for _, line := range unfoldLDIF(raw) {
		if suffix, ok := parseOlcSuffix(line); ok && suffix != "" {
			out = append(out, suffix)
		}
	}
	return out
}

func unfoldLDIF(raw string) []string {
	lines := make([]string, 0)
	var current strings.Builder
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, " ") && current.Len() > 0 {
			current.WriteString(line[1:])
			continue
		}
		if current.Len() > 0 {
			lines = append(lines, current.String())
		}
		current.Reset()
		current.WriteString(line)
	}
	if current.Len() > 0 {
		lines = append(lines, current.String())
	}
	return lines
}

func parseOlcSuffix(line string) (string, bool) {
	line = strings.TrimSpace(line)
	lower := strings.ToLower(line)
	switch {
	case strings.HasPrefix(lower, "olcsuffix::"):
		encoded := strings.TrimSpace(line[len("olcSuffix::"):])
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(encoded)
		}
		if err != nil {
			return "", false
		}
		return string(decoded), true
	case strings.HasPrefix(lower, "olcsuffix:"):
		return strings.Trim(strings.TrimSpace(line[len("olcSuffix:"):]), `"`), true
	default:
		return "", false
	}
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
