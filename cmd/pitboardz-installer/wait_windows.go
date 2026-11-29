//go:build windows

package main

import (
	"fmt"
	"syscall"
)

const (
	processSynchronizeAccess = 0x00100000
	infiniteWait             = 0xFFFFFFFF
	waitObjectSignaled       = 0x00000000
)

var (
	waitKernel32        = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess     = waitKernel32.NewProc("OpenProcess")
	procWaitForProcess  = waitKernel32.NewProc("WaitForSingleObject")
	procCloseWaitHandle = waitKernel32.NewProc("CloseHandle")
)

func waitForProcessExit(processID int) error {
	processHandle, _, openErr := procOpenProcess.Call(processSynchronizeAccess, 0, uintptr(processID))
	if processHandle == 0 {
		if openErr == syscall.Errno(87) {
			return nil
		}
		return fmt.Errorf("open process %d: %w", processID, openErr)
	}
	defer procCloseWaitHandle.Call(processHandle)

	waitResult, _, waitErr := procWaitForProcess.Call(processHandle, infiniteWait)
	if waitResult != waitObjectSignaled {
		return fmt.Errorf("wait for process %d returned %#x: %w", processID, waitResult, waitErr)
	}
	return nil
}
