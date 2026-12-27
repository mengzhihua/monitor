//go:build !linux && !darwin && !windows

package storage

import "context"

func disks(context.Context) []Disk { return []Disk{} }
