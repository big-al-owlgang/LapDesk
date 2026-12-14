package main

import (
	"path/filepath"
	syncatomic "sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const workTimerID = 0x4c46

var (
	enumWindows   = shellUser.NewProc("EnumWindows")
	visibleWindow = shellUser.NewProc("IsWindowVisible")
	readTitle     = shellUser.NewProc("GetWindowTextW")
	readClass     = shellUser.NewProc("GetClassNameW")
	queryImage    = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")
	visitBrowser  = windows.NewCallback(checkBrowser)
	matchedWindow bool // EnumWindows and its callback run on the UI thread
)

func browserOpen() bool {
	matchedWindow = false
	enumWindows.Call(visitBrowser, 0)
	return matchedWindow
}

// Include minimized browser windows. Filter by class before reading a title
// and verify the browser executable on a match. Retain only the boolean.
func checkBrowser(hwnd, _ uintptr) uintptr {
	if ok, _, _ := visibleWindow.Call(hwnd); ok == 0 {
		return 1
	}
	var class [64]uint16
	readClass.Call(hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	switch windows.UTF16ToString(class[:]) {
	case "Chrome_WidgetWin_1", "MozillaWindowClass":
	default:
		return 1
	}
	var title [1024]uint16
	readTitle.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	text := windows.UTF16ToString(title[:])
	if !siteName.MatchString(text) {
		return 1
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid); err != nil {
		return 1
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 1
	}
	defer windows.CloseHandle(process)
	var image [1024]uint16
	size := uint32(len(image))
	ok, _, _ := queryImage.Call(uintptr(process), 0, uintptr(unsafe.Pointer(&image[0])), uintptr(unsafe.Pointer(&size)))
	if ok != 0 && matchesDA(filepath.Base(windows.UTF16ToString(image[:])), text) {
		matchedWindow = true
		return 0
	}
	return 1
}

// All state except the published status belongs to the window thread.
type workWatcher struct {
	window     reminderWindow
	preview    reminderWindow
	settings   workSettings
	schedule   workSchedule
	lastStatus syncatomic.Value
	receiver   *companion
	serial     int
}

type workReport struct {
	Text    string `json:"text"`
	CanTest bool   `json:"canTest"`
}

func (w *workWatcher) init(hwnd uintptr, eval func(string)) {
	w.window.kind = workNotice
	w.window.init(hwnd, eval)
	w.window.onWork = w.answer
	w.preview.kind = testNotice
	w.preview.init(hwnd, eval)
}
func (w *workWatcher) status() workReport {
	s, _ := w.lastStatus.Load().(workReport)
	return s
}
func (w *workWatcher) clearNotices() {
	w.window.receive(reminderPlan{})
	w.preview.receive(reminderPlan{})
}
func (w *workWatcher) stop() {
	killTimer.Call(w.window.parent, workTimerID)
	w.clearNotices()
	if w.receiver != nil {
		w.receiver.server.Close()
		w.receiver = nil
	}
	w.schedule = workSchedule{}
	w.lastStatus.Store(workReport{})
	w.settings = workSettings{}
}
func (w *workWatcher) configure(raw []byte, clock lapIndicator) {
	cfg := workPreferences(raw, clock)
	if cfg == w.settings {
		return
	}
	if cfg.mode != w.settings.mode {
		w.stop()
		if cfg.mode == "extension" {
			w.receiver, _ = listenCompanion()
		}
	}
	w.settings = cfg
	w.schedule = workSchedule{}
	w.clearNotices()
	if cfg.mode == "" {
		return
	}
	if id, _, _ := setTimer.Call(w.window.parent, workTimerID, 5000, 0); id == 0 {
		w.lastStatus.Store(workReport{Text: "Windows could not schedule reminders. Restart Lapdesk."})
		return
	}
	w.poll()
}

// Run the saved detector again. Test the same topmost Windows dialog without
// answering the real question, advancing its schedule or touching any lap.
func (w *workWatcher) testPopup() {
	w.poll()
	if !w.status().CanTest || w.preview.popup != 0 {
		return
	}
	w.serial++
	w.preview.receive(reminderPlan{ID: w.serial, Title: "DataAnnotation detected", Project: "This is a test. Your clock and next reminder are unchanged."})
	if w.preview.popup == 0 {
		w.lastStatus.Store(workReport{Text: "DataAnnotation detected, but Windows could not open the test pop-up.", CanTest: true})
	}
}
func (w *workWatcher) poll() {
	cfg := w.settings
	if cfg.mode == "" {
		return
	}
	now := time.Now()
	ms := now.UnixMilli()
	if !cfg.eligible || cfg.deadline > 0 && ms >= cfg.deadline {
		w.schedule = workSchedule{}
		w.clearNotices()
		w.lastStatus.Store(workReport{Text: "Reminders paused for this entry."})
		return
	}
	detected := false
	status := "No matching window. Select the DA tab in its own browser window."
	if cfg.mode == "titles" {
		// A failed enumeration must not be mistaken for a match.
		detected = browserOpen()
		if detected {
			status = "Matching browser window found."
		}
	} else if w.receiver == nil {
		status = "Local port 41283 is busy. Close the conflicting app and restart Lapdesk, or choose window titles."
	} else {
		connected, open := w.receiver.state(now)
		detected = open
		status = "Waiting for the extension. Click its clock icon to check now."
		if connected {
			status = "Connected. No DataAnnotation tab found."
			if open {
				status = "Connected. DataAnnotation tab found."
			}
		}
	}
	if !w.schedule.step(ms, cfg.minutes, detected) {
		if !detected {
			w.clearNotices()
		}
		w.lastStatus.Store(workReport{Text: status + w.schedule.progress(ms), CanTest: detected})
		return
	}
	w.preview.receive(reminderPlan{})
	if w.window.popup == 0 {
		w.serial++
		w.window.receive(reminderPlan{ID: w.serial, Title: "Are you working?", Project: "DataAnnotation is open and the clock is stopped.\r\nOpen Lapdesk to choose a project and start a lap."})
	}
	if w.window.popup == 0 {
		status += " Could not display the reminder. Retrying."
	} else {
		status += " Reminder open."
	}
	w.lastStatus.Store(workReport{Text: status})
}
func (w *workWatcher) answer(yes bool) {
	w.window.receive(reminderPlan{})
	w.schedule.answered(time.Now().UnixMilli(), w.settings.minutes)
	w.poll()
	if yes {
		postWindow.Call(w.window.parent, wmOpenLapdesk, 0, 0)
		w.window.eval("window.showWorkTimer?.()")
	}
}
