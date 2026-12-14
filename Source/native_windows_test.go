package main

import (
	"net/http"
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
	b.reminders.plan = reminderPlan{ID: 99, Title: "Task reminder", Project: "Example"}
	b.message(wmToTray, 0, 0)
	if b.reminders.popup == 0 || !visible(b.reminders.popup) {
		t.Fatal("Minimizing lost a pending task alert")
	}
	b.reminders.receive(reminderPlan{})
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
		checkReminderText(t, r)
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
	// Model the companion's yes/no state without requiring a real DA session.
	// The preview can only follow a match and must not answer a real reminder.
	b.work.settings = workSettings{mode: "extension", minutes: 1, eligible: true}
	receiver := &companion{server: &http.Server{}, sessions: map[string]presence{}}
	b.work.receiver = receiver
	b.work.testPopup()
	if b.work.preview.popup != 0 || b.work.status().CanTest {
		t.Fatal("test offered without a signal")
	}
	receiver.sessions["sample"] = presence{time.Now(), true}
	b.work.poll()
	next := b.work.schedule.next
	if !b.work.status().CanTest || next == 0 {
		t.Fatal("missing signal", b.work.status())
	}
	b.work.testPopup()
	checkButton(&b.work.preview, 2)
	if b.work.schedule.next != next {
		t.Fatal("test changed deadline")
	}
	b.work.testPopup()
	b.work.schedule.next = time.Now().UnixMilli() - 1
	b.message(wmTimer, workTimerID, 0)
	if b.work.preview.popup != 0 || b.work.status().CanTest {
		t.Fatal("preview took priority over real reminder")
	}
	checkButton(&b.work.window, 2)
	if b.work.schedule.next < time.Now().UnixMilli()+59000 {
		t.Fatal("Ask later failed")
	}
	b.work.schedule.next = time.Now().UnixMilli() - 1
	b.message(wmTimer, workTimerID, 0)
	checkButton(&b.work.window, 6)
	if !strings.Contains(script, "showWorkTimer") {
		t.Fatal("work prompt did not return to timer")
	}
	b.message(wmOpenLapdesk, 0, 0)
	if !visible(h) {
		t.Fatal("restore command failed")
	}
	b.work.testPopup()
	b.work.configure([]byte(`{"daMode":"extension","daInterval":1}`), lapIndicator{phase: timing})
	if b.work.preview.popup != 0 || b.work.window.popup != 0 || b.work.status().CanTest || b.work.schedule.next != 0 {
		t.Fatal("reminder or preview survived starting the clock")
	}
	b.work.stop()
	showWindow.Call(h, 0)
	b.reminders.receive(reminderPlan{ID: 1, Title: "Task reminder", Project: strings.Repeat("W", 120) + "  (+12 more)", Snooze: "Snooze 5 min"})
	checkReminderText(t, &b.reminders)
	b.reminders.receive(reminderPlan{ID: 1, Title: "Task reminder", Project: "Due now"})
	snooze, _, _ := shellUser.NewProc("GetDlgItem").Call(b.reminders.popup, 3)
	if visible(snooze) {
		t.Fatal("Snooze still visible immediately before expiry")
	}
	b.reminders.receive(reminderPlan{ID: 1, Title: "Task reminder", Project: "Sample", Snooze: "Snooze 1 min"})
	checkButton(&b.reminders, 3)
	if !strings.Contains(script, "replyToTask?.(1,true)") {
		t.Fatal(script)
	}
}

// Measure the controls using the real dialog font. A large empty label
// can still truncate the first line if an ellipsis style is accidentally set.
func checkReminderText(t *testing.T, r *reminderWindow) {
	t.Helper()
	for _, id := range []uintptr{10, 11, 2, 3, 4, 6} {
		control, _, _ := shellUser.NewProc("GetDlgItem").Call(r.popup, id)
		if control == 0 {
			continue
		}
		var label [512]uint16
		length, _, _ := readTitle.Call(control, uintptr(unsafe.Pointer(&label[0])), uintptr(len(label)))
		if length == 0 {
			continue
		}
		var area struct{ left, top, right, bottom int32 }
		shellUser.NewProc("GetClientRect").Call(control, uintptr(unsafe.Pointer(&area)))
		dc, _, _ := shellUser.NewProc("GetDC").Call(control)
		font, _, _ := shellUser.NewProc("SendMessageW").Call(control, 0x31, 0, 0)
		sel := gdi.NewProc("SelectObject")
		old, _, _ := sel.Call(dc, font)
		rect := area
		flags := uintptr(0x400 | 0x800)
		if id == 11 {
			flags |= 0x10 | 0x2000 // DT_WORDBREAK | DT_EDITCONTROL
			style, _, _ := shellUser.NewProc("GetWindowLongW").Call(control, ^uintptr(15))
			if style&0xc000 != 0 {
				t.Error("message would be shortened to one line")
			}
		}
		height, _, _ := shellUser.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(&label[0])), length, uintptr(unsafe.Pointer(&rect)), flags)
		sel.Call(dc, old)
		shellUser.NewProc("ReleaseDC").Call(control, dc)
		if height == 0 || rect.right > area.right || rect.bottom > area.bottom {
			t.Errorf("window %d control %d needs %dx%d, available %dx%d", r.kind, id, rect.right, rect.bottom, area.right, area.bottom)
		}
	}
}
