// Package sshinv inventories the local SSH and SFTP service without keys.
package sshinv

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type Snapshot struct {
	Listening       bool   `json:"listening"`
	Port            int    `json:"port"`
	PasswordAuth    bool   `json:"password_auth"`
	PubkeyAuth      bool   `json:"pubkey_auth"`
	PermitRootLogin string `json:"permit_root_login,omitempty"`
	SFTP            bool   `json:"sftp"`
	Reason          string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		Port:            22,
		PasswordAuth:    true,
		PubkeyAuth:      true,
		PermitRootLogin: "prohibit-password",
	}
	if raw, err := os.ReadFile("/etc/ssh/sshd_config"); err == nil {
		parseSSHD(string(raw), &out)
	}
	for _, path := range sshdDropIns() {
		if raw, err := os.ReadFile(path); err == nil {
			parseSSHD(string(raw), &out)
		}
	}
	out.Listening = tcpListening(out.Port)
	if !out.Listening && !configPresent() {
		out.Reason = "未检测到本机 SSH 服务"
	}
	return out
}

func configPresent() bool {
	if _, err := os.Stat("/etc/ssh/sshd_config"); err == nil {
		return true
	}
	return len(sshdDropIns()) > 0
}

func sshdDropIns() []string {
	matches, err := filepath.Glob("/etc/ssh/sshd_config.d/*.conf")
	if err != nil {
		return nil
	}
	sort.Strings(matches)
	return matches
}

func parseSSHD(raw string, out *Snapshot) {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		if key == "match" {
			return
		}
		value := fields[1]
		switch key {
		case "port":
			if port, err := strconv.Atoi(value); err == nil && port > 0 {
				out.Port = port
			}
		case "passwordauthentication":
			out.PasswordAuth = yes(value)
		case "pubkeyauthentication":
			out.PubkeyAuth = yes(value)
		case "permitrootlogin":
			out.PermitRootLogin = strings.ToLower(value)
		case "subsystem":
			if strings.EqualFold(value, "sftp") {
				out.SFTP = true
			}
		}
	}
}

func yes(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "on", "1":
		return true
	default:
		return false
	}
}
