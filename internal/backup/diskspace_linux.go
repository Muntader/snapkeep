//go:build linux

package backup

import (
	"fmt"
	"log"
	"syscall"
)

const minFreeBytes = 500 * 1024 * 1024

func checkDiskSpace(path string) error {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		log.Printf("Warning: could not check disk space for %s: %v", path, err)
		return nil
	}
	availBytes := stat.Bavail * uint64(stat.Bsize)
	if availBytes < minFreeBytes {
		return fmt.Errorf("low disk space in %s: %d bytes available (need at least %d)", path, availBytes, minFreeBytes)
	}
	return nil
}
