package core

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestFileLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "x.lock")
	ctx := context.Background()

	// shared locks don't exclude each other, but an exclusive one
	s1, err := lockFile(ctx, path, false)
	assert.NoError(t, err)
	s2, err := tryLockFile(path, false)
	assert.NoError(t, err)
	assert.NotNil(t, s2)
	ex, err := tryLockFile(path, true)
	assert.NoError(t, err)
	assert.Nil(t, ex)

	// waiting is canceled with the context
	cctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	_, err = lockFile(cctx, path, true)
	assert.ErrorIs(t, err, context.DeadlineExceeded)

	// a waiting exclusive lock gets it once the shared ones are released
	done := make(chan *fileLock)
	go func() {
		l, err := lockFile(ctx, path, true)
		assert.NoError(t, err)
		done <- l
	}()
	s1.unlock()
	s2.unlock()
	ex = <-done
	s3, err := tryLockFile(path, false)
	assert.NoError(t, err)
	assert.Nil(t, s3)
	ex.unlock()
}
