// Package snaps lists read-only btrfs and ZFS snapshots.
package snaps

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

type Item struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Source  string `json:"source,omitempty"`
	Created string `json:"created,omitempty"`
}

type Snapshot struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Items     []Item `json:"items"`
}

func Inspect() Snapshot {
	out := Snapshot{Items: []Item{}}
	btrfs, btrfsErr := listBtrfs()
	zfs, zfsErr := listZFS()
	out.Items = append(out.Items, btrfs...)
	out.Items = append(out.Items, zfs...)
	btrfsMissing := missingTool(btrfsErr, "btrfs")
	zfsMissing := missingTool(zfsErr, "zfs")
	switch {
	case btrfsErr == nil || zfsErr == nil || len(out.Items) > 0:
		out.Available = true
		if btrfsErr != nil && !btrfsMissing {
			out.Reason = "btrfs 快照读取失败：" + btrfsErr.Error()
		}
		if zfsErr != nil && !zfsMissing {
			if out.Reason != "" {
				out.Reason += "；"
			}
			out.Reason += "ZFS 快照读取失败：" + zfsErr.Error()
		}
	case btrfsMissing && zfsMissing:
		out.Reason = "未找到 btrfs 或 zfs 工具，无法列出快照"
	default:
		out.Reason = firstError(btrfsErr, zfsErr)
	}
	return out
}

func listBtrfs() ([]Item, error) {
	if _, err := exec.LookPath("btrfs"); err != nil {
		return nil, err
	}
	parts, err := disk.Partitions(false)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]Item, 0)
	var first error
	for _, part := range parts {
		if part.Fstype != "btrfs" || part.Mountpoint == "" || seen[part.Mountpoint] {
			continue
		}
		seen[part.Mountpoint] = true
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		raw, err := exec.CommandContext(ctx, "btrfs", "subvolume", "list", "-s", part.Mountpoint).Output()
		cancel()
		if err != nil {
			if first == nil {
				first = fmt.Errorf("%s: %w", part.Mountpoint, err)
			}
			continue
		}
		out = append(out, parseBtrfs(part.Mountpoint, string(raw))...)
	}
	if first != nil && len(out) == 0 {
		return out, first
	}
	return out, first
}

func listZFS() ([]Item, error) {
	if _, err := exec.LookPath("zfs"); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "zfs", "list", "-H", "-t", "snapshot", "-o", "name,creation").Output()
	if err != nil {
		return nil, err
	}
	return parseZFS(string(raw)), nil
}

func parseBtrfs(mount, raw string) []Item {
	out := make([]Item, 0)
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		path := ""
		created := ""
		for i := 0; i < len(fields); i++ {
			if fields[i] == "path" && i+1 < len(fields) {
				path = strings.Join(fields[i+1:], " ")
			}
			if fields[i] == "otime" && i+2 < len(fields) {
				created = fields[i+1] + " " + fields[i+2]
			}
		}
		if path == "" {
			continue
		}
		out = append(out, Item{Name: path, Kind: "btrfs", Source: mount, Created: created})
	}
	return out
}

func parseZFS(raw string) []Item {
	out := make([]Item, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, created, _ := strings.Cut(line, "\t")
		if name == "" {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			name = fields[0]
			if len(fields) > 1 {
				created = strings.Join(fields[1:], " ")
			}
		}
		out = append(out, Item{Name: name, Kind: "zfs", Created: strings.TrimSpace(created)})
	}
	return out
}

func missingTool(err error, name string) bool {
	return err != nil && strings.Contains(err.Error(), name) && (strings.Contains(err.Error(), "executable file not found") || strings.Contains(err.Error(), "not found"))
}

func firstError(errs ...error) string {
	for _, err := range errs {
		if err != nil {
			return "无法列出快照：" + err.Error()
		}
	}
	return "无法列出快照"
}
