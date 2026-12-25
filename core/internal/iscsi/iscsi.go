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
		item := Target{IQN: entry.Name(), LUNs: []string{}}
		lunRoot := filepath.Join(root, entry.Name(), "tpgt_1", "lun")
		luns, err := os.ReadDir(lunRoot)
		if err == nil {
			for _, lun := range luns {
				if lun.IsDir() {
					item.LUNs = append(item.LUNs, lun.Name())
				}
			}
		}
		out = append(out, item)
	}
	return out
}
