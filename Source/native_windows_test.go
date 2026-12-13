package main

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// Only for an isolated Windows desktop. This creates a disposable top-level
// window and uses the shipped subclass, shell icon and native dialog callbacks.
func TestNativeTrayAndQuestions(t *testing.T) {
	if os.Getenv("LAPDESK_DESKTOP_TEST") != "1" {
		t.Skip("set LAPDESK_DESKTOP_TEST=1 on a disposable Windows desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s, err := openStorage(t.TempDir())
	check(t, err)
	h, _, err := shellUser.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(ptr("STATIC"))),
		uintptr(unsafe.Pointer(ptr("Lapdesk tray test"))), 0xcf0000, 10, 10, 480, 460, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer shellUser.NewProc("DestroyWindow").Call(h)
	var script string
	eval := func(s string) { script = s }
	b := &taskbar{hwnd: h, store: s, setTitle: func(string) {}}
	b.reminders.init(h, eval)
	b.resumeWindow.kind = resumeNotice
	b.resumeWindow.init(h, eval)
	b.work.init(h, eval)
	b.installIcons()
	defer b.releaseIcons()
	b.tray.init(h, b.icons[0])
	defer b.tray.remove()
	if b.icons[0] == 0 || b.icons[1] == 0 {
		t.Fatal("embedded icons missing")
	}
	check(t, guardWindow(h, s, b))
	b.sync()
	visible := func(w uintptr) bool { v, _, _ := visibleWindow.Call(w); return v != 0 }
	minimize := func() {
		showWindow.Call(h, 5)
		showWindow.Call(h, 6)
		b.message(wmToTray, 0, 0)
	}
	minimize()
	if b.tray.active {
		if visible(h) {
			t.Fatal("window still visible after minimizing to tray")
		}
		b.message(wmTrayIcon, 0, 0x400)
		if !visible(h) || b.tray.active {
			t.Fatal("tray select did not restore")
		}
		t.Log("Shell accepted the icon and tray select restored the window")
	} else {
		explorer, _, _ := shellUser.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(ptr("Shell_TrayWnd"))), 0)
		if explorer != 0 || !visible(h) {
			t.Fatal("tray insertion or fallback failed")
		}
		t.Log("No Explorer in runner session. Verified visible taskbar fallback.")
		b.tray.restore()
	}
	check(t, s.save([]byte("{\"projects\":[],\"laps\":[],\"tray\":false}"), false))
	minimize()
	if b.tray.active || !visible(h) {
		t.Fatal("ignored tray opt-out")
	}
	showWindow.Call(h, 0)
	if _, ok := sessionIdleAge(); !ok {
		t.Fatal("Windows input age unavailable")
	}
	// Use a snoozed reply that is now due. No physical input is generated.
	now := time.Now().UnixMilli()
	b.clock = lapIndicator{phase: stopped, resume: resumeTarget{idleStop{0, 1, now - 600000, now - 200000, 5}, now - 1000}}
	b.watchReturn(now)
	if b.pending == 0 || !strings.Contains(script, "askResume") {
		t.Fatal("no return signal")
	}
	checkButton := func(r *reminderWindow, id uintptr) {
		if r.popup == 0 || !visible(r.popup) {
			t.Fatal("native prompt not visible", r.kind)
		}
		button, _, _ := shellUser.NewProc("GetDlgItem").Call(r.popup, id)
		if button == 0 {
			t.Fatal("missing button", id)
		}
		shellUser.NewProc("SendMessageW").Call(button, 0xf5, 0, 0) // BM_CLICK
		if r.popup != 0 {
			t.Fatal("button did not dismiss prompt", id)
		}
	}
	for _, id := range []uintptr{2, 6, 4} {
		b.showResume(b.pending)
		checkButton(&b.resumeWindow, id)
		if !strings.Contains(script, "answerResume") {
			t.Fatal(script)
		}
		b.resumeWindow.plan.ID = 0
	}
	b.clearResume()
	b.work.window.receive(reminderPlan{ID: 1, Title: "Are you working?"})
	checkButton(&b.work.window, 6)
	if !strings.Contains(script, "showWorkTimer") {
		t.Fatal("work prompt did not return to timer")
	}
	b.message(wmOpenLapdesk, 0, 0)
	if !visible(h) {
		t.Fatal("restore command failed")
	}
	showWindow.Call(h, 0)
	b.reminders.receive(reminderPlan{ID: 1, Title: "Task reminder", Snooze: "Snooze"})
	checkButton(&b.reminders, 3)
	if !strings.Contains(script, "replyToTask?.(1,true)") {
		t.Fatal(script)
	}
}
