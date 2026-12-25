// Package firewall inventories local firewall rules without changing them.
package firewall

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

type Rule struct {
	Source string `json:"source"`
	Text   string `json:"text"`
}

type Snapshot struct {
	Engine string `json:"engine,omitempty"`
	Rules  []Rule `json:"rules"`
	Reason string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Rules: []Rule{}}
	if raw, err := run("ufw", "status", "numbered"); err == nil {
		out.Engine = "ufw"
		out.Rules = parseLines("ufw", string(raw))
		return out
	}
	if raw, err := run("firewall-cmd", "--list-all"); err == nil {
		out.Engine = "firewalld"
		out.Rules = parseLines("firewalld", string(raw))
		return out
	}
	if raw, err := run("iptables", "-S"); err == nil {
		out.Engine = "iptables"
		out.Rules = parseLines("iptables", string(raw))
		return out
	}
	out.Reason = "未找到 ufw、firewalld 或 iptables，或当前账号无法读取规则"
	return out
}

func parseLines(source, raw string) []Rule {
	out := make([]Rule, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(strings.ToLower(line), "status:") {
			continue
		}
		out = append(out, Rule{Source: source, Text: line})
		if len(out) >= 200 {
			break
		}
	}
	return out
}

func run(name string, args ...string) ([]byte, error) {
	if _, err := exec.LookPath(name); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}
