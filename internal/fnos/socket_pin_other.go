//go:build fnos && !linux

package fnos

import "os"

// pinSocketFile only pins inodes on Linux, where an O_PATH descriptor keeps an
// unlinked socket from having its inode recycled. Other platforms compare
// socket identity through os.SameFile alone.
func pinSocketFile(string) (*os.File, os.FileInfo) {
	return nil, nil
}
