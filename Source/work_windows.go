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
	settings   workSettings
	schedule   workSchedule
	lastStatus syncatomic.Value
	receiver   *companion
	serial     int
}

func (w *workWatcher) init(hwnd uintptr, eval func(string)) {
	w.window.kind = workNotice
	w.window.init(hwnd, eval)
	w.window.onWork = w.answer
}
func (w *workWatcher) status() string {
	s, _ := w.lastStatus.Load().(string)
	return s
}
func (w *workWatcher) stop() {
	killTimer.Call(w.window.parent, workTimerID)
	w.window.receive(reminderPlan{})
	if w.receiver != nil {
		w.receiver.server.Close()
		w.receiver = nil
	}
	w.schedule = workSchedule{}
	w.lastStatus.Store("")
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
	w.window.receive(reminderPlan{})
	if cfg.mode == "" {
		return
	}
	setTimer.Call(w.window.parent, workTimerID, 5000, 0)
	w.poll()
}
func (w *workWatcher) poll() {
	cfg := w.settings
	if cfg.mode == "" {
		return
	}
	if !cfg.eligible {
		w.lastStatus.Store("Reminders paused for this entry.")
		return
	}
	now := time.Now()
	detected := false
	status := "No matching browser window."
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
	w.lastStatus.Store(status)
	if !w.schedule.step(now.UnixMilli(), cfg.minutes, detected && (cfg.deadline == 0 || now.UnixMilli() < cfg.deadline)) {
		if w.window.plan.ID != 0 {
			w.window.receive(reminderPlan{})
		}
		return
	}
	if w.window.plan.ID == 0 {
		w.serial++
		w.window.receive(reminderPlan{ID: w.serial, Title: "Are you working?", Project: "DataAnnotation is open and the clock is stopped.\r\nOpen Lapdesk to choose a project and start a lap."})
	}
}
func (w *workWatcher) answer(yes bool) {
	w.window.receive(reminderPlan{})
	w.schedule.answered(time.Now().UnixMilli(), w.settings.minutes)
	if yes {
		postWindow.Call(w.window.parent, wmOpenLapdesk, 0, 0)
		w.window.eval("window.showWorkTimer?.()")
	}
}
