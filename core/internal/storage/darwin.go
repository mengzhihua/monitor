//go:build darwin

package storage

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"
)

// diskutil exposes physical stores separately from synthesized APFS containers.
// Never include serial numbers, UUIDs or raw command output in the inventory.
func disks(ctx context.Context) []Disk {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return appleDisks(func(args ...string) []byte {
		if ctx.Err() != nil {
			return nil
		}
		out, err := exec.CommandContext(ctx, "/usr/sbin/diskutil", args...).Output()
		if err != nil {
			return nil
		}
		return out
	})
}

func plistKeys(raw []byte) map[string]*etree.Element {
	doc := etree.NewDocument()
	if doc.ReadFromBytes(raw) != nil {
		return nil
	}
	dict := doc.FindElement("/plist/dict")
	if dict == nil {
		return nil
	}
	keys := map[string]*etree.Element{}
	elements := dict.ChildElements()
	for i := 0; i+1 < len(elements); i += 2 {
		if elements[i].Tag == "key" {
			keys[elements[i].Text()] = elements[i+1]
		}
	}
	return keys
}

func appleDisks(run func(...string) []byte) []Disk {
	out := []Disk{}
	whole := plistKeys(run("list", "-plist", "physical"))["WholeDisks"]
	if whole == nil {
		return out
	}
	for _, e := range whole.SelectElements("string") {
		name := e.Text()
		number, ok := strings.CutPrefix(name, "disk")
		if !ok || number == "" || strings.Trim(number, "0123456789") != "" {
			continue
		}
		fields := plistKeys(run("info", "-plist", name))
		value := func(key string) string {
			if v := fields[key]; v != nil {
				return v.Text()
			}
			return ""
		}
		if value("DeviceIdentifier") != name || value("VirtualOrPhysical") == "Virtual" {
			continue
		}
		item := Disk{Name: name, Model: value("MediaName"), Bus: value("BusProtocol")}
		item.Size, _ = strconv.ParseUint(value("TotalSize"), 10, 64)
		if s := fields["SolidState"]; s != nil && (s.Tag == "true" || s.Tag == "false") {
			rot := s.Tag == "false"
			item.Rotational = &rot
		}
		switch value("SMARTStatus") {
		case "Verified":
			item.Smart = "passed"
		case "Failing":
			item.Smart = "failed"
		default:
			item.Smart = "unknown"
		}
		out = append(out, item)
	}
	return out
}
