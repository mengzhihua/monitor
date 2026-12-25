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
	return inspectPaths(
		"/etc/security/faillock.conf",
		[]string{"/etc/pam.d/common-auth", "/etc/pam.d/system-auth", "/etc/pam.d/sshd"},
	)
}

func inspectPaths(faillockPath string, pamPaths []string) Snapshot {
	out := Snapshot{}
	if raw, err := os.ReadFile(faillockPath); err == nil {
		out.Engine = "faillock"
		parseFaillock(string(raw), &out)
	}
	engine, args := scanPAM(pamPaths)
	if engine != "" {
		out.Enabled = true
		if out.Engine != "" && out.Engine != engine {
			out.Deny = 0
			out.UnlockTime = 0
			out.FailInterval = 0
		}
		out.Engine = engine
		applyPAMArgs(args, &out)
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

func scanPAM(paths []string) (string, map[string]int) {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if engine, args := parsePAM(string(raw)); engine != "" {
			return engine, args
		}
	}
	return "", nil
}

func parsePAM(raw string) (string, map[string]int) {
	args := map[string]int{}
	engine := ""
	for _, line := range activePAMLines(raw) {
		fields := strings.Fields(line)
		module := ""
		for _, field := range fields {
			base := strings.ToLower(field)
			if strings.HasSuffix(base, "pam_faillock.so") {
				module = "faillock"
				break
			}
			if strings.HasSuffix(base, "pam_tally2.so") {
				module = "tally2"
				break
			}
		}
		if module == "" {
			continue
		}
		if engine == "" {
			engine = module
		}
		if engine != module {
			continue
		}
		for _, field := range fields {
			key, value, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			n, err := strconv.Atoi(value)
			if err != nil {
				continue
			}
			switch strings.ToLower(key) {
			case "deny", "unlock_time", "fail_interval":
				args[strings.ToLower(key)] = n
			}
		}
	}
	return engine, args
}

func activePAMLines(raw string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

func applyPAMArgs(args map[string]int, out *Snapshot) {
	if args == nil {
		return
	}
	if n, ok := args["deny"]; ok {
		out.Deny = n
	}
	if n, ok := args["unlock_time"]; ok {
		out.UnlockTime = n
	}
	if n, ok := args["fail_interval"]; ok {
		out.FailInterval = n
	}
}
