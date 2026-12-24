package hostfiles

import "golang.org/x/sys/windows"

func diskUsage(dir string) (uint64, uint64, error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, err
	}
	var free, total, totalFree uint64
	if err = windows.GetDiskFreeSpaceEx(path, &free, &total, &totalFree); err != nil {
		return 0, 0, err
	}
	return free, total, nil
}
