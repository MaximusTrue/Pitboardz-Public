//go:build windows

package updateflow

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func replaceFile(source, destination string) error {
	// A progress reader or virus scanner may briefly hold the destination open
	// without delete sharing. Retry that contention without exposing partial data.
	var err error
	for attempt := 0; attempt < 50; attempt++ {
		err = os.Rename(source, destination)
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return err
}
