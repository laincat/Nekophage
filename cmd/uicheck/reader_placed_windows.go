//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// A reader window that was built before its web view existed, and never rebuilt,
// shows its toolbar and an empty page area while the page itself loads fine: the
// web view exists but was never placed in the window. Asking the page what it
// shows cannot tell that apart from a working window (the page renders either
// way), so the check looks at the window tree: this process has to own a visible
// child of the class the web view uses.

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procEnumWindows   = user32.NewProc("EnumWindows")
	procEnumChildProc = user32.NewProc("EnumChildWindows")
	procGetClassName  = user32.NewProc("GetClassNameW")
	procGetWindowRect = user32.NewProc("GetWindowRect")
	procGetWindowPID  = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVis   = user32.NewProc("IsWindowVisible")
)

type winRect struct{ Left, Top, Right, Bottom int32 }

// webViewInWindow reports whether this process has a visible, non-empty child of
// the class MyGo's web view uses, and describes what it found.
func webViewInWindow() (bool, string) {
	self := uint32(syscall.Getpid())
	var found bool
	var seen []string

	cb := syscall.NewCallback(func(hwnd uintptr, l uintptr) uintptr {
		var pid uint32
		procGetWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != self {
			return 1
		}
		procEnumChildProc.Call(hwnd, syscall.NewCallback(func(child uintptr, l uintptr) uintptr {
			class := className(child)
			if class != "Chrome_WidgetWin_0" {
				return 1
			}
			var r winRect
			procGetWindowRect.Call(child, uintptr(unsafe.Pointer(&r)))
			vis, _, _ := procIsWindowVis.Call(child)
			w, h := r.Right-r.Left, r.Bottom-r.Top
			seen = append(seen, fmt.Sprintf("%s %dx%d visible=%v", class, w, h, vis == 1))
			// Placement shows in the child being visible, not in its size: the
			// web view of a native window is composited, so its own window can
			// report 0x0 and still paint.
			if vis == 1 {
				found = true
			}
			return 1
		}), 0)
		return 1
	})
	procEnumWindows.Call(cb, 0)

	if len(seen) == 0 {
		return false, "no web view window in this process"
	}
	return found, fmt.Sprintf("web view windows: %v", seen)
}

func className(hwnd uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := procGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}
