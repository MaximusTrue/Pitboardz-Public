//go:build windows

package plugin

import (
	"net"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

var (
	overlayUser32         = windows.NewLazySystemDLL("user32.dll")
	overlayEnumWindows    = overlayUser32.NewProc("EnumWindows")
	overlayWindowProcess  = overlayUser32.NewProc("GetWindowThreadProcessId")
	overlayVisible        = overlayUser32.NewProc("IsWindowVisible")
	overlayIconic         = overlayUser32.NewProc("IsIconic")
	overlayClientRect     = overlayUser32.NewProc("GetClientRect")
	overlayClientToScreen = overlayUser32.NewProc("ClientToScreen")
	overlayForeground     = overlayUser32.NewProc("GetForegroundWindow")
	overlayDPIContext     = overlayUser32.NewProc("SetThreadDpiAwarenessContext")
	// Allocate the callback once: Windows callback trampolines cannot be freed.
	overlayWindowCallback = syscall.NewCallback(inspectOverlayGameWindow)
	overlayWindowMutex    sync.Mutex
	overlayWindowResult   overlayGameWindow
)

func inspectOverlayGameWindow(handle, parameter uintptr) uintptr {
	var processID uint32
	overlayWindowProcess.Call(handle, uintptr(unsafe.Pointer(&processID)))
	if processID != uint32(os.Getpid()) {
		return 1
	}
	visible, _, _ := overlayVisible.Call(handle)
	iconic, _, _ := overlayIconic.Call(handle)
	if visible == 0 || iconic != 0 {
		return 1
	}
	var rectangle struct{ Left, Top, Right, Bottom int32 }
	var origin struct{ X, Y int32 }
	success, _, _ := overlayClientRect.Call(handle, uintptr(unsafe.Pointer(&rectangle)))
	if success == 0 || rectangle.Right <= 0 || rectangle.Bottom <= 0 {
		return 1
	}
	success, _, _ = overlayClientToScreen.Call(handle, uintptr(unsafe.Pointer(&origin)))
	if success == 0 {
		return 1
	}
	result := &overlayWindowResult
	// Ignore small helper windows and choose the largest game client area.
	if int64(rectangle.Right)*int64(rectangle.Bottom) <= int64(result.Width)*int64(result.Height) {
		return 1
	}
	foreground, _, _ := overlayForeground.Call()
	*result = overlayGameWindow{X: origin.X, Y: origin.Y, Width: rectangle.Right, Height: rectangle.Bottom, Foreground: foreground == handle}
	return 1
}

func currentOverlayGameWindow() *overlayGameWindow {
	// EnumWindows invokes the callback synchronously. Serialize its result storage
	// instead of passing a Go pointer through an integer callback parameter.
	overlayWindowMutex.Lock()
	defer overlayWindowMutex.Unlock()
	// MX Bikes can run DPI-unaware. Read physical pixels on this thread only;
	// otherwise Windows virtualizes the rectangle and Electron scales it twice.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if overlayDPIContext.Find() == nil {
		previous, _, _ := overlayDPIContext.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
		if previous != 0 {
			defer overlayDPIContext.Call(previous)
		}
	}
	overlayWindowResult = overlayGameWindow{}
	overlayEnumWindows.Call(overlayWindowCallback, 0)
	result := overlayWindowResult
	if result.Width == 0 || result.Height == 0 {
		return nil
	}
	return &result
}

func listenOverlayPipe(name string) (net.Listener, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(name, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;" + user.User.Sid.String() + ")",
	})
}
