package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// advisory lock (flock) on a file, shared by every process using the cache dir (rolling deploys, worker instances):
// released on unlock or when the process dies, so a crash never leaves it held.
// each lockFile() call opens its own file, so goroutines of the same process exclude each other too
type fileLock struct {
	f *os.File
}

// how often a blocked lock is retried
const fileLockPollInterval = 50 * time.Millisecond

func openLockFile(path string) (*os.File, error) {
	err := os.MkdirAll(filepath.Dir(path), 0755)
	if err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0644)
}

func flockMode(exclusive bool) int {
	if exclusive {
		return syscall.LOCK_EX
	}
	return syscall.LOCK_SH
}

// waits for the lock until the context is done
func lockFile(ctx context.Context, path string, exclusive bool) (*fileLock, error) {
	f, err := openLockFile(path)
	if err != nil {
		return nil, err
	}
	for {
		// non-blocking and polled: a blocking flock can't be canceled
		err = syscall.Flock(int(f.Fd()), flockMode(exclusive)|syscall.LOCK_NB)
		if err == nil {
			return &fileLock{f: f}, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			f.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, ctx.Err()
		case <-time.After(fileLockPollInterval):
		}
	}
}

// returns nil if the lock is held by someone else
func tryLockFile(path string, exclusive bool) (*fileLock, error) {
	f, err := openLockFile(path)
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(f.Fd()), flockMode(exclusive)|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		f.Close()
		return nil, nil
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &fileLock{f: f}, nil
}

func (l *fileLock) unlock() {
	// closing the file releases the lock
	l.f.Close()
}
