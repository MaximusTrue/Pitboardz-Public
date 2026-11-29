//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	mxBikesSteamURL  = "steam://rungameid/655500"
	showNormalWindow = 1
)

var (
	launchShell32     = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = launchShell32.NewProc("ShellExecuteW")
)

func launchMXBikes() error {
	openVerb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return fmt.Errorf("encode ShellExecute verb: %w", err)
	}
	steamURL, err := syscall.UTF16PtrFromString(mxBikesSteamURL)
	if err != nil {
		return fmt.Errorf("encode Steam URL: %w", err)
	}

	result, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(openVerb)),
		uintptr(unsafe.Pointer(steamURL)),
		0,
		0,
		showNormalWindow,
	)
	if result <= 32 {
		return fmt.Errorf("open %s: ShellExecuteW returned %d", mxBikesSteamURL, result)
	}
	return nil
}
