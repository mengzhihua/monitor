//go:build unix

package hostfiles

import (
	"fmt"
	"os"
	"syscall"
)

func downloadFileID(_ *os.File, info os.FileInfo) (string, error) {
	stat := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%x/%x", stat.Dev, stat.Ino), nil
}

const duplicateOpenFlags = syscall.O_NONBLOCK | syscall.O_NOFOLLOW
