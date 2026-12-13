package main

import (
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const reminderTimerID = 0x4c45

// This window has no owner, so it is visible even with Lapdesk minimized.
// It never takes the keyboard focus merely because a warning arrived.
type reminderWindow struct {
	parent, popup, callback uintptr
	eval                    func(string)
	plan                    reminderPlan
	kind                    dialogKind
	onWork                  func(bool)
}

func (r *reminderWindow) init(hwnd uintptr, eval func(string)) {
	r.parent = hwnd
	r.eval = eval
	r.callback = windows.NewCallback(r.message)
}

func (r *reminderWindow) hide() {
	if h := r.popup; h != 0 {
		r.popup = 0
		shellUser.NewProc("DestroyWindow").Call(h)
	}
}
func (r *reminderWindow) stop() {
	if r.kind == taskNotice {
		killTimer.Call(r.parent, reminderTimerID)
	}
	r.hide()
}

func (r *reminderWindow) arm() {
	if delay := r.plan.delay(time.Now().UnixMilli()); delay != 0 {
		setTimer.Call(r.parent, reminderTimerID, delay, 0)
	} else {
		killTimer.Call(r.parent, reminderTimerID)
	}
}
func (r *reminderWindow) wake(force bool) {
	if force || r.plan.Next > 0 && r.plan.Next <= time.Now().UnixMilli() {
		r.eval("window.wakeTasks?.()")
	}
	r.arm()
}
func (r *reminderWindow) receive(plan reminderPlan) {
	fresh := plan.ID != r.plan.ID
	r.plan = plan
	if r.kind == taskNotice {
		r.arm()
	}
	if fresh || plan.ID == 0 {
		r.hide()
	}
	if plan.ID <= 0 {
		return
	}
	if !fresh {
		if r.popup != 0 && r.kind == taskNotice {
			r.setText(r.popup, 11, plan.Project)
			if button, _, _ := shellUser.NewProc("GetDlgItem").Call(r.popup, 3); button != 0 {
				if plan.Snooze == "" {
					showWindow.Call(button, 0)
				} else {
					r.setText(r.popup, 3, plan.Snooze)
					showWindow.Call(button, 4)
				}
			}
		}
		return
	}
	foreground, _, _ := shellUser.NewProc("GetForegroundWindow").Call()
	minimized, _, _ := shellUser.NewProc("IsIconic").Call(r.parent)
	if foreground == r.parent && minimized == 0 && r.kind != workNotice {
		return
	} // in-app controls are already visible
	r.showDialog(reminderTemplate(plan.Snooze != "", r.kind))
}
func (r *reminderWindow) showDialog(b []byte) {
	var module windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module); err != nil {
		return
	}

	win, _, _ := shellUser.NewProc("CreateDialogIndirectParamW").Call(uintptr(module), uintptr(unsafe.Pointer(&b[0])), 0, r.callback, 0)
	runtime.KeepAlive(b)
	if win == 0 {
		shellUser.NewProc("FlashWindow").Call(r.parent, 1)
		shellUser.NewProc("MessageBeep").Call(0x40)
		return
	}
	r.popup = win
	var rect, area struct{ left, top, right, bottom int32 }
	ok, _, _ := shellUser.NewProc("GetWindowRect").Call(win, uintptr(unsafe.Pointer(&rect)))
	got, _, _ := shellUser.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0) // SPI_GETWORKAREA
	if ok != 0 && got != 0 {
		x := max(area.left, area.right-(rect.right-rect.left)-18)
		y := max(area.top, area.bottom-(rect.bottom-rect.top)-18)
		if r.kind != taskNotice {
			y = area.top + 18
		}
		shellUser.NewProc("SetWindowPos").Call(win, ^uintptr(0), uintptr(x), uintptr(y), 0, 0, 0x11) // topmost, no activation or resize
	}
	shellUser.NewProc("ShowWindow").Call(win, 4) // SW_SHOWNOACTIVATE
	shellUser.NewProc("MessageBeep").Call(0x40)
}
func (r *reminderWindow) setText(h, id uintptr, text string) {
	shellUser.NewProc("SetDlgItemTextW").Call(h, id, uintptr(unsafe.Pointer(ptr(text))))
}
func (r *reminderWindow) message(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x110: // WM_INITDIALOG
		r.setText(h, 10, r.plan.Title)
		r.setText(h, 11, r.plan.Project)
		if r.plan.Snooze != "" {
			r.setText(h, 3, r.plan.Snooze)
		}
		return 1
	case 0x10, 0x111: // WM_CLOSE or WM_COMMAND
		id := wp & 0xffff
		if h != r.popup || msg == 0x111 && wp>>16 != 0 {
			return 0
		}
		if msg == 0x10 {
			id = 2
		}
		if r.kind == workNotice {
			if id != 6 && id != 2 {
				return 0
			}
			r.onWork(id == 6)
			return 1
		}
		if r.kind == resumeNotice {
			if id != 6 && id != 2 && id != 4 {
				return 0
			}
			at, serial := time.Now().UnixMilli(), r.plan.ID
			r.hide()
			if id == 4 {
				postWindow.Call(r.parent, wmOpenLapdesk, 0, 0)
			}
			r.eval(fmt.Sprintf("window.answerResume?.(%d,%d,%d)", serial, id, at))
			return 1
		}
		if id != 2 && id != 3 {
			return 0
		}
		snooze := msg == 0x111 && id == 3
		serial := r.plan.ID
		r.hide()
		// Only numbers and a boolean enter the script. The view rechecks
		// the project, timer and current warning before saving the response.
		r.eval(fmt.Sprintf("window.replyToTask?.(%d,%t)", serial, snooze))
		return 1
	}
	return 0
}
