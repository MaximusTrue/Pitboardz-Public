//go:build !windows

package plugin

import (
	"fmt"
	"net"
)

func listenOverlayPipe(name string) (net.Listener, error) {
	return nil, fmt.Errorf("plugin overlay launch requires Windows")
}

func currentOverlayGameWindow() *overlayGameWindow { return nil }
