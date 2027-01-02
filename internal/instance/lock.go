package instance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

var ErrInUse = errors.New("application data directory is already in use")

const lockFileName = ".apace-instance.lock"

type Lock struct {
	file *os.File
	once sync.Once
	err  error
}

func Acquire(directory string) (*Lock, error) {
	path := filepath.Join(directory, lockFileName)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening application instance lock: %w", err)
	}
	if err := lockFile(file); err != nil {
		_ = file.Close()
		if lockIsConflict(err) {
			return nil, fmt.Errorf("%w: %s", ErrInUse, directory)
		}
		return nil, fmt.Errorf("locking application instance: %w", err)
	}
	return &Lock{file: file}, nil
}

func (l *Lock) Close() error {
	if l == nil {
		return nil
	}
	l.once.Do(func() {
		l.err = errors.Join(unlockFile(l.file), l.file.Close())
	})
	return l.err
}
