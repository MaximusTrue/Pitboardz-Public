//go:build windows

package main

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func acquireInstallLock(directory string) (func(), error) {
	digest := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(directory))))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Local\PitBoardz-Install-%x`, digest[:16]))
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("another PitBoardz installer is already running")
	}
	if err != nil {
		return nil, err
	}
	return func() { windows.CloseHandle(handle) }, nil
}

func captureProcessWait(processID int) (func(time.Duration) error, func(), error) {
	finished := func(time.Duration) error { return nil }
	closeNothing := func() {}
	if processID <= 0 {
		return finished, closeNothing, nil
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(processID))
	if err == windows.ERROR_INVALID_PARAMETER {
		return finished, closeNothing, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return func(timeout time.Duration) error {
		result, err := windows.WaitForSingleObject(handle, uint32(timeout/time.Millisecond))
		if err != nil {
			return err
		}
		if result != windows.WAIT_OBJECT_0 {
			return fmt.Errorf("process %d is still running", processID)
		}
		return nil
	}, func() { windows.CloseHandle(handle) }, nil
}

func matchingProcess(match func(string) bool) (bool, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		handle, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if openErr != nil {
			continue
		}
		buffer := make([]uint16, 32768)
		length := uint32(len(buffer))
		queryErr := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &length)
		windows.CloseHandle(handle)
		if queryErr == nil && match(windows.UTF16ToString(buffer[:length])) {
			return true, nil
		}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return false, err
	}
	return false, nil
}

func processesUnder(root string) (bool, error) {
	prefix := strings.ToLower(filepath.Clean(root)) + string(filepath.Separator)
	return matchingProcess(func(path string) bool { return strings.HasPrefix(strings.ToLower(path), prefix) })
}

func ensureGameStopped(gameDir string) error {
	running, err := matchingProcess(func(path string) bool {
		name := strings.ToLower(filepath.Base(path))
		return strings.EqualFold(filepath.Dir(path), gameDir) && strings.HasPrefix(name, "mxbikes") && strings.HasSuffix(name, ".exe")
	})
	if err != nil {
		return err
	}
	if running {
		return fmt.Errorf("close MX Bikes before installing PitBoardz")
	}
	return nil
}
