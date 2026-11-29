//go:build !windows

package main

import "errors"

func waitForProcessExit(int) error {
	return errors.New("waiting for a Windows process is not supported on this platform")
}
