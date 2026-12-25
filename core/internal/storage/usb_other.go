//go:build !linux

package storage

func usbDisks() []Disk { return []Disk{} }
