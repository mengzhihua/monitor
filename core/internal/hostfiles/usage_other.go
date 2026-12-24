//go:build !unix && !windows

package hostfiles

import "errors"

func diskUsage(string) (uint64, uint64, error) {
	return 0, 0, errors.New("此系统无法读取磁盘空间")
}
