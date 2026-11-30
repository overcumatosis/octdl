package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	lockStaleAfter = 30 * time.Minute
	lockWait       = 5 * time.Second
)

// Lock serializes mutating operations (install, update, uninstall).
type Lock struct {
	path string
}

func Acquire(paths Paths) (*Lock, error) {
	if err := paths.Ensure(); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(paths.Home, ".lock")
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = f.WriteString(strconv.Itoa(os.Getpid()) + "\n" + time.Now().Format(time.RFC3339) + "\n")
			_ = f.Close()
			return &Lock{path: lockPath}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create lock %s: %w", lockPath, err)
		}
		if info, statErr := os.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > lockStaleAfter {
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("another octdl process is running (lock: %s)", lockPath)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (l *Lock) Release() {
	if l != nil && l.path != "" {
		_ = os.Remove(l.path)
	}
}
