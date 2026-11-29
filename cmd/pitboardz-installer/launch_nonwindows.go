//go:build !windows

package main

import "errors"

func launchMXBikes() error {
	return errors.New("launching MX Bikes is only supported on Windows")
}
