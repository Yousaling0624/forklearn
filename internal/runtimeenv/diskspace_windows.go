//go:build windows

package runtimeenv

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func freeDiskBytes(dir string) (uint64, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return 0, fmt.Errorf("abs dir: %w", err)
	}
	ptr, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return 0, fmt.Errorf("utf16 path: %w", err)
	}
	var freeBytesAvailable, totalNumberOfBytes, totalNumberOfFreeBytes uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeBytesAvailable, &totalNumberOfBytes, &totalNumberOfFreeBytes); err != nil {
		return 0, fmt.Errorf("GetDiskFreeSpaceEx: %w", err)
	}
	return freeBytesAvailable, nil
}
