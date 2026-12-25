// Package lockinv inventories local account lockout policy.
package lockinv

import (
	"os"
	"strconv"
	"strings"
)

type Snapshot struct {
	Enabled      bool   `json:"enabled"`
	Engine       string `json:"engine,omitempty"`
	Deny         int    `json:"deny,omitempty"`
	UnlockTime   int    `json:"unlock_time,omitempty"`
	FailInterval int    `json:"fail_interval,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{}
	if raw, err := os.ReadFile("/etc/security/faillock.conf"); err == nil {
		out.Engine = "faillock"
		parseFaillock(string(raw), &out)
	}
	if pamEnabled("/etc/pam.d/common-auth") || pamEnabled("/etc/pam.d/system-auth") || pamEnabled("/etc/pam.d/sshd") {
		out.Enabled = true
		if out.Engine == "" {
			out.Engine = pamEngine()
		}
	}
	if !out.Enabled && out.Engine == "" {
		out.Reason = "未检测到本机账号保护"
	}
	return out
}

func parseFaillock(raw string, out *Snapshot) {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			if strings.EqualFold(strings.TrimSpace(line), "even_deny_root") {
				continue
			}
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "deny":
			out.Deny = n
		case "unlock_time":
			out.UnlockTime = n
		case "fail_interval":
			out.FailInterval = n
		}
	}
}

func pamEnabled(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	text := strings.ToLower(string(raw))
	return strings.Contains(text, "pam_faillock.so") || strings.Contains(text, "pam_tally2.so")
}

func pamEngine() string {
	for _, path := range []string{"/etc/pam.d/common-auth", "/etc/pam.d/system-auth", "/etc/pam.d/sshd"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := strings.ToLower(string(raw))
		if strings.Contains(text, "pam_faillock.so") {
			return "faillock"
		}
		if strings.Contains(text, "pam_tally2.so") {
			return "tally2"
		}
	}
	return ""
}
