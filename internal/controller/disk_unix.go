//go:build !windows

package controller

import "golang.org/x/sys/unix"

// freeSpace returns the bytes that can still be written to dir's disk.
func freeSpace(dir string) (int64, error) {
	var fs unix.Statfs_t
	if err := unix.Statfs(dir, &fs); err != nil {
		return 0, err
	}
	return int64(fs.Bavail) * int64(fs.Bsize), nil
}
