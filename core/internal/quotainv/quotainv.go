// Package quotainv inventories local disk quotas.
package quotainv

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

type Entry struct {
	User  string `json:"user"`
	Used  string `json:"used,omitempty"`
	Soft  string `json:"soft,omitempty"`
	Hard  string `json:"hard,omitempty"`
	Mount string `json:"mount,omitempty"`
}

type Snapshot struct {
	Available bool    `json:"available"`
	Entries   []Entry `json:"entries"`
	Reason    string  `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Entries: []Entry{}}
	if _, err := exec.LookPath("repquota"); err != nil {
		out.Reason = "未找到 repquota，无法读取磁盘配额"
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "repquota", "-a").CombinedOutput()
	if err != nil {
		out.Reason = "无法读取磁盘配额：" + strings.TrimSpace(string(raw))
		if out.Reason == "无法读取磁盘配额：" {
			out.Reason = "无法读取磁盘配额"
		}
		return out
	}
	out.Available = true
	out.Entries = parseRepquota(string(raw))
	return out
}

func parseRepquota(raw string) []Entry {
	out := make([]Entry, 0)
	mount := ""
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "*** Report for user quotas on device ") {
			mount = strings.TrimSpace(strings.TrimPrefix(line, "*** Report for user quotas on device "))
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[0] == "User" || strings.HasPrefix(fields[0], "-") || fields[0] == "Block" {
			continue
		}
		if fields[0] == "root" || isUser(fields[0]) {
			item := Entry{User: fields[0], Mount: mount}
			if len(fields) >= 3 {
				item.Used = fields[2]
			}
			if len(fields) >= 4 {
				item.Soft = fields[3]
			}
			if len(fields) >= 5 {
				item.Hard = fields[4]
			}
			out = append(out, item)
		}
	}
	return out
}

func isUser(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' && r != '.' {
			return false
		}
	}
	return true
}
