//go:build !windows

package updateflow

import "os"

func replaceFile(source, destination string) error { return os.Rename(source, destination) }
