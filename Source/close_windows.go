package main

import (
	"errors"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A WebView beforeunload handler alone cannot veto closing the native frame.
// Subclass only our own window, on its creating thread, and delegate all
// messages except guarded close requests and our own timer and preview requests.
func guardWindow(hwnd uintptr, store *storage, bar *taskbar) error {
	user := windows.NewLazySystemDLL("user32.dll")
	set := user.NewProc("SetWindowLongPtrW")
	call := user.NewProc("CallWindowProcW")
	box := user.NewProc("MessageBoxW")
	const wndProcIndex = ^uintptr(3) // GWLP_WNDPROC (-4)
	const wmClose = 0x0010
	var prev uintptr
	callback := windows.NewCallback(func(window, msg, wp, lp uintptr) uintptr {
		if msg == wmClose {
			if issue := store.exitWarning(); issue != "" {
				box.Call(window, uintptr(unsafe.Pointer(ptr(issue))), uintptr(unsafe.Pointer(ptr("Lapdesk"))), 0x40)
				return 0
			}
			if hasFutureTasks([]byte(store.current()), time.Now().UnixMilli()) {
				text := "Keep Lapdesk minimized for task reminders?\n\nYes keeps reminders on. No closes Lapdesk. Deadlines keep advancing while closed, and missed reminders are checked next time you open the app."
				choice, _, _ := box.Call(window, uintptr(unsafe.Pointer(ptr(text))), uintptr(unsafe.Pointer(ptr("Lapdesk · Task reminders"))), 0x43)
				if choice == 6 { // IDYES
					user.NewProc("ShowWindow").Call(window, 6) // SW_MINIMIZE
					return 0
				}
				if choice != 7 {
					return 0
				} // IDCANCEL or unavailable
			}
		}
		if bar.message(msg, wp, lp) {
			return 0
		}
		result, _, _ := call.Call(prev, window, msg, wp, lp)
		return result
	})
	prev, _, _ = set.Call(hwnd, wndProcIndex, callback)
	if prev == 0 {
		return errors.New("Could not activate the project close guard. Please reopen Lapdesk.")
	}
	return nil
}
