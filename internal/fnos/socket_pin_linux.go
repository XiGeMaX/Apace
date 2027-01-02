//go:build fnos && linux

package fnos

import (
	"os"

	"golang.org/x/sys/unix"
)

// pinSocketFile opens an O_PATH reference to path. While the reference stays
// open the kernel cannot recycle the inode, so a socket created after this file
// is unlinked cannot compare equal to it through os.SameFile.
func pinSocketFile(path string) (*os.File, os.FileInfo) {
	fd, err := unix.Open(path, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		_ = unix.Close(fd)
		return nil, nil
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil
	}
	return file, info
}
