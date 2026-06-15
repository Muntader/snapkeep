//go:build !linux

package backup

func checkDiskSpace(path string) error {
	return nil
}
