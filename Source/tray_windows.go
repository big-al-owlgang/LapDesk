package main

import (
	"golang.org/x/sys/windows"
	"runtime"
	"unsafe"
)

const (
	wmTrayIcon    = 0x8000 + 110
	wmToTray      = 0x8000 + 111
	wmOpenLapdesk = 0x8000 + 112
	trayAdd       = 0
	trayModify    = 1
	trayDelete    = 2
	trayVersion   = 4
	trayOpen      = 10
	trayQuit      = 11
	restoreSignal = "Local\\Lapdesk.OpenWindow.30"
)

var notifyIcon = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
var postWindow = shellUser.NewProc("PostMessageW")
var showWindow = shellUser.NewProc("ShowWindow")
var foregroundWindow = shellUser.NewProc("SetForegroundWindow")

type trayIcon struct {
	data            trayData
	active, modern  bool
	explorerRestart uintptr
}

func (t *trayIcon) send(cmd uintptr) bool {
	ok, _, _ := notifyIcon.Call(cmd, uintptr(unsafe.Pointer(&t.data)))
	runtime.KeepAlive(t)
	return ok != 0
}
func (t *trayIcon) init(hwnd, icon uintptr) {
	t.data = trayData{Size: uint32(unsafe.Sizeof(trayData{})), Window: hwnd, ID: 1, Callback: wmTrayIcon, Icon: icon}
	t.explorerRestart, _, _ = shellUser.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(ptr("TaskbarCreated"))))
}
func (t *trayIcon) add(frame taskbarFrame) bool {
	if t.active {
		return true
	}
	if t.data.Icon == 0 || t.explorerRestart == 0 || notifyIcon.Find() != nil {
		return false
	}
	t.data.tooltip(frame)
	t.data.Flags = 1 | 2 | 4 | 128 // NIF_MESSAGE, NIF_ICON, NIF_TIP, NIF_SHOWTIP
	if !t.send(trayAdd) {
		return false
	}
	t.active = true
	t.data.Version = 4
	t.modern = t.send(trayVersion)
	return true
}
func (t *trayIcon) remove() {
	if !t.active {
		return
	}
	t.active = false
	t.send(trayDelete)
}
func (t *trayIcon) update(frame taskbarFrame) {
	if !t.active {
		return
	}
	t.data.tooltip(frame)
	t.data.Flags = 4 | 128
	if !t.send(trayModify) {
		t.remove()
		if !t.add(frame) {
			t.restore()
		}
	}
}
func (t *trayIcon) restore() {
	showWindow.Call(t.data.Window, 9) // SW_RESTORE
	foregroundWindow.Call(t.data.Window)
	t.remove()
}
func (t *trayIcon) menu() {
	menu, _, _ := shellUser.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		t.restore()
		return
	}
	defer shellUser.NewProc("DestroyMenu").Call(menu)
	appendItem := shellUser.NewProc("AppendMenuW")
	appendItem.Call(menu, 0, trayOpen, uintptr(unsafe.Pointer(ptr("Open Lapdesk"))))
	appendItem.Call(menu, 0x800, 0, 0)
	appendItem.Call(menu, 0, trayQuit, uintptr(unsafe.Pointer(ptr("Exit"))))
	var cursor struct{ X, Y int32 }
	shellUser.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&cursor)))
	h := t.data.Window
	foregroundWindow.Call(h)
	choice, _, _ := shellUser.NewProc("TrackPopupMenuEx").Call(menu, 0x182, uintptr(cursor.X), uintptr(cursor.Y), h, 0)
	postWindow.Call(h, 0, 0, 0)
	if choice == trayOpen || choice == trayQuit {
		t.restore()
	}
	if choice == trayQuit {
		postWindow.Call(h, 0x10, 0, 0)
	} // WM_CLOSE uses the normal save guard
}
func (b *taskbar) trayMessage(msg, wp, lp uintptr) bool {
	t := &b.tray
	switch msg {
	case wmSize:
		if wp == 1 {
			postWindow.Call(b.hwnd, wmToTray, 0, 0)
		} else {
			t.remove()
		}
	case wmToTray:
		iconic, _, _ := shellUser.NewProc("IsIconic").Call(b.hwnd)
		if iconic != 0 && !t.active && minimizeToTray([]byte(b.store.current())) && t.add(b.shown) {
			showWindow.Call(b.hwnd, 0) // SW_HIDE only after the icon was accepted
		}
		// An in-app prompt which was already visible should not disappear
		// when the user minimizes to the taskbar or notification area.
		if iconic != 0 && b.pending != 0 && b.resumeWindow.plan.ID == b.pending && b.resumeWindow.popup == 0 {
			b.resumeWindow.plan.ID = 0
			b.showResume(b.pending)
		}
		if iconic != 0 && b.reminders.popup == 0 && b.reminders.plan.ID > 0 {
			current := b.reminders.plan
			b.reminders.plan.ID = 0
			b.reminders.receive(current)
		}
		return true
	case wmOpenLapdesk:
		t.restore()
		return true
	case wmTrayIcon:
		if !t.active {
			return true
		}
		event := lp & 0xffff
		if event == 0x400 || event == 0x401 || event == 0x202 || event == 0x203 {
			t.restore() // NIN_SELECT, NIN_KEYSELECT or left-click
		} else if event == 0x7b || (event == 0x205 && !t.modern) {
			t.menu() // WM_CONTEXTMENU or legacy right-click
		}
		return true
	case wmDestroy:
		t.remove()
	default:
		if msg != 0 && msg == t.explorerRestart && t.active {
			t.active = false
			if !t.add(b.shown) {
				t.restore()
			}
			return true
		}
	}
	return false
}

// A second shortcut launch can reopen a minimized window. The file lock
// still prevents two timers from sharing the same data.
func restoreExisting() bool {
	event, err := windows.OpenEvent(2, false, ptr(restoreSignal)) // EVENT_MODIFY_STATE
	if err != nil {
		return false
	}
	defer windows.CloseHandle(event)
	return windows.SetEvent(event) == nil
}
func listenForRestore(hwnd uintptr) func() {
	event, err := windows.CreateEvent(nil, 0, 0, ptr(restoreSignal))
	if err != nil {
		return func() {}
	}
	quit, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			result, err := windows.WaitForSingleObject(event, windows.INFINITE)
			if err != nil || result != 0 {
				return
			}
			select {
			case <-quit:
				return
			default:
				postWindow.Call(hwnd, wmOpenLapdesk, 0, 0)
			}
		}
	}()
	return func() {
		close(quit)
		windows.SetEvent(event)
		<-done
		windows.CloseHandle(event)
	}
}
