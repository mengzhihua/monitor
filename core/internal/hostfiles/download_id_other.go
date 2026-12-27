//go:build !unix && !windows

package hostfiles

import "os"

// Platforms without a native file ID retain the size and modification-time revision.
func downloadFileID(*os.File, os.FileInfo) (string, error) { return "", nil }

const duplicateOpenFlags = 0
