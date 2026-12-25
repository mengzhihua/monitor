// Package ldapinv inventories the local LDAP directory without bind secrets.
package ldapinv

import (
	"bufio"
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
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.EqualFold(fields[0], "suffix") {
			out = append(out, strings.Trim(fields[1], `"`))
		}
	}
	return out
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
		scanner := bufio.NewScanner(strings.NewReader(string(raw)))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(strings.ToLower(line), "olcsuffix:") {
				out = append(out, strings.TrimSpace(line[len("olcSuffix:"):]))
			}
		}
		return nil
	})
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
