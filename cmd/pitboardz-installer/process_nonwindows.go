//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func acquireInstallLock(directory string) (func(), error) {
	path := filepath.Join(directory, ".pitboardz-install.lock")
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, err
	}
	return func() { os.Remove(path) }, nil
}

func captureProcessWait(processID int) (func(time.Duration) error, func(), error) {
	if processID > 0 {
		return nil, nil, fmt.Errorf("process handoff requires Windows")
	}
	return func(time.Duration) error { return nil }, func() {}, nil
}

func processesUnder(root string) (bool, error) { return false, nil }
func ensureGameStopped(gameDir string) error   { return nil }
