// Package iscsi inventories local iSCSI targets.
package iscsi

import (
	"os"
	"path/filepath"
	"strings"
)

type Target struct {
	IQN  string   `json:"iqn"`
	LUNs []string `json:"luns"`
}

type Snapshot struct {
	Targets []Target `json:"targets"`
	Reason  string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Targets: listLIO()}
	if len(out.Targets) == 0 {
		out.Reason = "未检测到本机 iSCSI 目标"
	}
	return out
}

func listLIO() []Target {
	root := "/sys/kernel/config/target/iscsi"
	entries, err := os.ReadDir(root)
	if err != nil {
		return []Target{}
	}
	out := make([]Target, 0)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "iqn.") {
			continue
		}
		item := Target{IQN: entry.Name(), LUNs: listLUNs(filepath.Join(root, entry.Name()))}
		out = append(out, item)
	}
	return out
}

func listLUNs(targetDir string) []string {
	out := make([]string, 0)
	groups, err := os.ReadDir(targetDir)
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, group := range groups {
		if !group.IsDir() || !strings.HasPrefix(group.Name(), "tpgt_") {
			continue
		}
		luns, err := os.ReadDir(filepath.Join(targetDir, group.Name(), "lun"))
		if err != nil {
			continue
		}
		for _, lun := range luns {
			if !lun.IsDir() || seen[lun.Name()] {
				continue
			}
			seen[lun.Name()] = true
			out = append(out, lun.Name())
		}
	}
	return out
}
