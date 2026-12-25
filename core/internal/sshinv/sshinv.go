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

type sshdState struct {
	Snapshot
	seenPort     bool
	seenPassword bool
	seenPubkey   bool
	seenRoot     bool
	seenSFTP     bool
}

func Inspect() Snapshot {
	return inspectPath("/etc/ssh/sshd_config")
}

func inspectPath(path string) Snapshot {
	state := sshdState{Snapshot: Snapshot{
		Port:            22,
		PasswordAuth:    true,
		PubkeyAuth:      true,
		PermitRootLogin: "prohibit-password",
	}}
	loaded := false
	if raw, err := os.ReadFile(path); err == nil {
		parseSSHD(string(raw), path, &state, 0)
		loaded = true
	}
	out := state.Snapshot
	out.Listening = tcpListening(out.Port)
	if !out.Listening && !loaded {
		out.Reason = "未检测到本机 SSH 服务"
	}
	return out
}

func parseSSHD(raw, currentPath string, state *sshdState, depth int) {
	if depth > 8 {
		return
	}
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
		if key == "include" {
			for _, pattern := range fields[1:] {
				includePattern(pattern, currentPath, state, depth+1)
			}
			continue
		}
		value := fields[1]
		switch key {
		case "port":
			if state.seenPort {
				continue
			}
			if port, err := strconv.Atoi(value); err == nil && port > 0 {
				state.Port = port
				state.seenPort = true
			}
		case "passwordauthentication":
			if !state.seenPassword {
				state.PasswordAuth = yes(value)
				state.seenPassword = true
			}
		case "pubkeyauthentication":
			if !state.seenPubkey {
				state.PubkeyAuth = yes(value)
				state.seenPubkey = true
			}
		case "permitrootlogin":
			if !state.seenRoot {
				state.PermitRootLogin = strings.ToLower(value)
				state.seenRoot = true
			}
		case "subsystem":
			if !state.seenSFTP && strings.EqualFold(value, "sftp") {
				state.SFTP = true
				state.seenSFTP = true
			}
		}
	}
}

func includePattern(pattern, currentPath string, state *sshdState, depth int) {
	pattern = strings.Trim(pattern, `"'`)
	if pattern == "" {
		return
	}
	if !filepath.IsAbs(pattern) {
		pattern = filepath.Join(filepath.Dir(currentPath), pattern)
	}
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return
	}
	sort.Strings(matches)
	for _, match := range matches {
		raw, err := os.ReadFile(match)
		if err != nil {
			continue
		}
		parseSSHD(string(raw), match, state, depth)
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
