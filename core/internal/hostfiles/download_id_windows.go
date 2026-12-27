package hostfiles

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func downloadFileID(f *os.File, _ os.FileInfo) (string, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x/%x/%x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), nil
}

const duplicateOpenFlags = 0
