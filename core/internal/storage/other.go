//go:build !linux

package storage

func disks() []Disk { return []Disk{} }

func arrays() []Array { return []Array{} }
