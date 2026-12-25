package storage

import "strings"

type USBDevice struct {
	Name   string   `json:"name"`
	Model  string   `json:"model,omitempty"`
	Size   uint64   `json:"size"`
	Mounts []string `json:"mounts"`
}

func USB() []USBDevice {
	disks := usbDisks()
	volumes := volumes()
	out := make([]USBDevice, 0, len(disks))
	for _, disk := range disks {
		item := USBDevice{Name: disk.Name, Model: disk.Model, Size: disk.Size, Mounts: []string{}}
		prefix := "/dev/" + disk.Name
		for _, volume := range volumes {
			if volume.Device == prefix || strings.HasPrefix(volume.Device, prefix) {
				item.Mounts = append(item.Mounts, volume.Mount)
			}
		}
		out = append(out, item)
	}
	return out
}
