package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	web "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

//go:embed app.html
var page string

//go:embed ledger.js
var ledger string

//go:embed ui.js
var ui string

//go:embed plan.js
var planModel string

//go:embed planner.js
var planner string

//go:embed planner.css
var plannerStyle string

//go:embed design.css
var design string

//go:embed notices.txt
var notices string

func ptr(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func desktopArea() (screenRect, bool) {
	var area screenRect
	ok, _, _ := shellUser.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&area)), 0) // SPI_GETWORKAREA
	return area, ok != 0 && area.right > area.left && area.bottom > area.top
}
func warn(s string) {
	windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(ptr(s))), uintptr(unsafe.Pointer(ptr("Lapdesk"))), 48)
}
func main() {
	runtime.LockOSThread()
	if err := run(); err != nil {
		warn(err.Error())
	}
}
func run() error {
	// Restrict DLL lookup to the system directory.
	if err := windows.SetDefaultDllDirectories(0x800); err != nil {
		return err
	}
	var nonce [24]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	token := hex.EncodeToString(nonce[:])
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return errors.New("Cannot locate Local AppData.")
	}
	stable := filepath.Join(base, "Lapdesk")
	if err := os.MkdirAll(stable, 0700); err != nil {
		return err
	}
	dir := filepath.Join(base, "Lapdesk-3")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, e := windows.CreateFile(ptr(filepath.Join(stable, "app.lock")), windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		if e == windows.ERROR_SHARING_VIOLATION && restoreExisting() {
			return nil
		}
		return errors.New("Close Lapdesk 2.9 first. Only one copy of Lapdesk can run at a time.\n" + e.Error())
	}
	defer windows.CloseHandle(lock)
	if v, err := webviewloader.GetInstalledVersion(); err != nil || v == "" {
		return errors.New("Please install Microsoft Edge WebView2 Runtime from Microsoft, then reopen Lapdesk.")
	}
	store, err := openStorage(dir)
	if err != nil {
		return err
	}
	stop := store.schedule(time.Minute)
	defer stop()
	os.WriteFile(filepath.Join(dir, "Notices.txt"), []byte(notices), 0600)
	area, available := desktopArea()
	x, y, width, height := area.initialWindow()
	w := web.NewWithOptions(web.WebViewOptions{DataPath: filepath.Join(dir, "View"), AutoFocus: true, WindowOptions: web.WindowOptions{Title: appTitle + "  •  Project timer", IconId: clockIconID, Width: uint(width), Height: uint(height), Center: available}})
	if w == nil {
		return errors.New("Unable to start WebView2.")
	}
	defer w.Destroy()
	w.SetSize(min(460, width), min(460, height), web.HintMin)
	bar := &taskbar{hwnd: uintptr(w.Window()), setTitle: w.SetTitle, store: store}
	if available {
		shellUser.NewProc("SetWindowPos").Call(bar.hwnd, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x14) // SWP_NOZORDER | SWP_NOACTIVATE
	}
	bar.reminders.init(bar.hwnd, w.Eval)
	defer bar.reminders.stop()
	bar.resumeWindow.kind = resumeNotice
	bar.resumeWindow.init(bar.hwnd, w.Eval)
	defer bar.resumeWindow.stop()
	bar.work.init(bar.hwnd, w.Eval)
	defer bar.work.stop()
	denied := errors.New("Invalid session")
	saveView := func(s string, restore bool, clear int) (*idleStop, error) {
		event, err := store.saveFromView([]byte(s), restore, clear)
		if err != nil {
			return nil, err
		}
		// Read the latest committed state on delivery. A timer callback
		// may have stopped the lap after this save was queued.
		w.Dispatch(bar.sync)
		return event, nil
	}
	bindings := map[string]interface{}{
		"showSaveFailure": func(key string) error {
			if key != token {
				return denied
			}
			w.Dispatch(func() {
				if minimized, _, _ := shellUser.NewProc("IsIconic").Call(bar.hwnd); minimized != 0 || bar.tray.active {
					bar.tray.restore()
				}
			})
			return nil
		},
		"showResume": func(key string, id int) error {
			if key != token || id <= 0 {
				return denied
			}
			w.Dispatch(func() { bar.showResume(id) })
			return nil
		},
		"testWorkPopup": func(key string) error {
			if key != token {
				return denied
			}
			w.Dispatch(bar.work.testPopup)
			return nil
		},
		"workStatus": func(key string) (workReport, error) {
			if key != token {
				return workReport{}, denied
			}
			return bar.work.status(), nil
		},
		"planReminder": func(key string, plan reminderPlan) error {
			if key != token || len(plan.Title) > 320 || len(plan.Project) > 1024 || len(plan.Snooze) > 72 || plan.Next < 0 || plan.ID < 0 {
				return denied
			}
			w.Dispatch(func() { bar.reminders.receive(plan) })
			return nil
		},
		"setNotesOpen": func(key string, open bool) error {
			if key != token {
				return denied
			}
			store.guardNotes(open)
			return nil
		},
		"clearLapHistory": func(key, s string, p int) (*idleStop, error) {
			if key != token || p < 0 {
				return nil, denied
			}
			return saveView(s, false, p)
		},
		"persist": func(key, s string, restore bool) (*idleStop, error) {
			if key != token {
				return nil, denied
			}
			return saveView(s, restore, -1)
		},
		"idleStatus": func(key string) (idleStatus, error) {
			if key != token {
				return idleStatus{}, denied
			}
			return store.readIdle(), nil
		},
		"readOriginal": func(key string) (string, error) {
			if key != token {
				return "", denied
			}
			return readOriginal(stable)
		},
		"readState": func(key string) (string, error) {
			if key != token {
				return "", denied
			}
			return store.current(), nil
		},
		"backupStatus": func(key string) (backupStatus, error) {
			if key != token {
				return backupStatus{}, denied
			}
			return store.status(), nil
		},
		"listBackups": func(key string) ([]string, error) {
			if key != token {
				return nil, denied
			}
			return store.copies()
		},
		"loadBackup": func(key, name string) (string, error) {
			if key != token {
				return "", denied
			}
			return store.loadCopy(name)
		},
		"showBackups": func(key string) error {
			if key != token {
				return denied
			}
			return exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), store.folder).Start()
		},
	}
	for name, fn := range bindings {
		if err := w.Bind(name, fn); err != nil {
			return err
		}
	}
	if err := w.Bind("exportFile", func(key, kind, csv string) error {
		if key != token {
			return errors.New("Invalid session")
		}
		if kind != "Laps" && kind != "Project-log" {
			return errors.New("Choose a valid report")
		}
		path := filepath.Join(dir, kind+"-"+time.Now().Format("20060102-150405.000")+".csv")
		if err := os.WriteFile(path, []byte("\xef\xbb\xbf"+csv), 0600); err != nil {
			return err
		}
		return exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), "/select,", path).Start()
	}); err != nil {
		return err
	}
	if err := guardWindow(bar.hwnd, store, bar); err != nil {
		return err
	}
	bar.installIcons()
	defer bar.releaseIcons()
	bar.tray.init(bar.hwnd, bar.icons[0])
	defer bar.tray.remove()
	stopRestore := listenForRestore(bar.hwnd)
	defer stopRestore()
	bar.rememberSize()
	bar.sync()
	bar.setupPreviews()
	w.SetHtml(strings.NewReplacer("/*DESIGN*/", design, "/*PLANCSS*/", plannerStyle, "/*PLAN*/", planModel, "/*PLANNER*/", planner, "/*LEDGER*/", ledger, "/*UI*/", strings.Replace(ui, "SESSION_TOKEN", token, 1)).Replace(page))
	w.Run()
	return nil
}
