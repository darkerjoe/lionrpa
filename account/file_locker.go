// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: account/file_locker
// +----------------------------------------------------------------------
package account

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Lease is one exclusive account Profile lease.
type Lease interface {
	Release() error
}

// Locker acquires exclusive cross-process leases for account Profiles.
type Locker interface {
	Acquire(ctx context.Context, accountID string) (Lease, error)
}

// FileLockerOptions configures a file-backed account locker.
type FileLockerOptions struct {
	Lease     time.Duration
	Heartbeat time.Duration
}

// FileLocker uses a heartbeat-refreshed lock file per account under
// <root>/locks. A lock whose mtime is older than Lease is considered stale.
type FileLocker struct {
	dir       string
	lease     time.Duration
	heartbeat time.Duration
}

// NewFileLocker creates a file-backed account profile locker.
func NewFileLocker(rootDir string, opts FileLockerOptions) (*FileLocker, error) {
	rootDir = strings.TrimSpace(rootDir)
	if rootDir == "" {
		return nil, fmt.Errorf("%w: account store root is required", ErrInvalid)
	}
	if opts.Lease < 0 || opts.Heartbeat < 0 {
		return nil, fmt.Errorf("%w: lock durations must not be negative", ErrInvalid)
	}
	if opts.Lease == 0 {
		opts.Lease = 2 * time.Minute
	}
	if opts.Heartbeat == 0 {
		opts.Heartbeat = opts.Lease / 4
		if opts.Heartbeat <= 0 {
			opts.Heartbeat = time.Second
		}
	}
	if opts.Heartbeat >= opts.Lease {
		return nil, fmt.Errorf("%w: lock heartbeat must be shorter than lease", ErrInvalid)
	}
	dir := filepath.Join(rootDir, "locks")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create account lock directory: %w", err)
	}
	return &FileLocker{dir: dir, lease: opts.Lease, heartbeat: opts.Heartbeat}, nil
}

// Acquire waits for an exclusive account Profile lease.
func (l *FileLocker) Acquire(ctx context.Context, accountID string) (Lease, error) {
	if l == nil || l.dir == "" {
		return nil, fmt.Errorf("%w: locker is not initialized", ErrInvalid)
	}
	if !accountIDPattern.MatchString(accountID) {
		return nil, fmt.Errorf("%w: invalid account ID", ErrInvalid)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	path := filepath.Join(l.dir, accountID+".lock")
	for {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_ = file.Close()
			lease := &fileLease{
				path:      path,
				heartbeat: l.heartbeat,
				done:      make(chan struct{}),
			}
			lease.wg.Add(1)
			go lease.heartbeatLoop()
			return lease, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("acquire account lock: %w", err)
		}
		if info, statErr := os.Stat(path); statErr == nil && time.Since(info.ModTime()) > l.lease {
			_ = os.Remove(path)
			continue
		}
		timer := time.NewTimer(50 * time.Millisecond)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

type fileLease struct {
	path      string
	heartbeat time.Duration
	done      chan struct{}
	wg        sync.WaitGroup
	once      sync.Once
	err       error
}

func (l *fileLease) heartbeatLoop() {
	defer l.wg.Done()
	ticker := time.NewTicker(l.heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-l.done:
			return
		case <-ticker.C:
			now := time.Now()
			_ = os.Chtimes(l.path, now, now)
		}
	}
}

// Release stops heartbeats and removes the lock file. It is idempotent.
func (l *fileLease) Release() error {
	if l == nil {
		return nil
	}
	l.once.Do(func() {
		close(l.done)
		l.wg.Wait()
		l.err = os.Remove(l.path)
		if errors.Is(l.err, fs.ErrNotExist) {
			l.err = nil
		}
	})
	return l.err
}
