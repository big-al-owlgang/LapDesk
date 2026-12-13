package main

import (
	"encoding/json"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	clockIconID                      = 1 // first RT_GROUP_ICON in rsrc_windows_amd64.syso
	clockTimerID                     = 0x4c44
	wmTimer                          = 0x0113
	wmSize                           = 0x0005
	wmDestroy                        = 0x0002
	wmSetIcon                        = 0x0080
	wmTimeChange                     = 0x001e
	wmPowerBroadcast                 = 0x0218
	wmDWMCompositionChanged          = 0x031e
	wmDWMSendIconicThumbnail         = 0x0323
	wmDWMSendIconicLivePreviewBitmap = 0x0326
	forceIconic                      = 7  // DWMWA_FORCE_ICONIC_REPRESENTATION
	hasIconic                        = 10 // DWMWA_HAS_ICONIC_BITMAP
)

var (
	shellUser        = windows.NewLazySystemDLL("user32.dll")
	setTimer         = shellUser.NewProc("SetTimer")
	killTimer        = shellUser.NewProc("KillTimer")
	gdi              = windows.NewLazySystemDLL("gdi32.dll")
	createDIB        = gdi.NewProc("CreateDIBSection")
	deleteBitmap     = gdi.NewProc("DeleteObject")
	dwm              = windows.NewLazySystemDLL("dwmapi.dll")
	setAttribute     = dwm.NewProc("DwmSetWindowAttribute")
	invalidateImages = dwm.NewProc("DwmInvalidateIconicBitmaps")
	setThumbnail     = dwm.NewProc("DwmSetIconicThumbnail")
	setPeek          = dwm.NewProc("DwmSetIconicLivePreviewBitmap")
)

// All fields belong to the window thread. The thumbnail does not rely on
// setInterval in the WebView, which Windows can suspend when minimized.
type taskbar struct {
	tray               trayIcon
	reminders          reminderWindow
	resumeWindow       reminderWindow
	resumeSeq, pending int
	work               workWatcher
	store              *storage
	hwnd               uintptr
	setTitle           func(string)
	clock              lapIndicator
	shown              taskbarFrame
	custom, cached     bool
	icons              [2]uintptr
	width, height      int
}

func (b *taskbar) installIcons() {
	// The class icon is also set at window creation. Explicitly select the
	// correct sizes for the caption, task switcher and taskbar.
	var module windows.Handle
	if windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module) != nil {
		return
	}
	for slot, metric := range []uintptr{49, 11} { // SM_CXSMICON, SM_CXICON
		size, _, _ := shellUser.NewProc("GetSystemMetrics").Call(metric)
		icon, _, _ := shellUser.NewProc("LoadImageW").Call(uintptr(module), clockIconID, 1, size, size, 0)
		if icon != 0 {
			b.icons[slot] = icon
			shellUser.NewProc("SendMessageW").Call(b.hwnd, wmSetIcon, uintptr(slot), icon)
		}
	}
}
func (b *taskbar) releaseIcons() {
	for _, icon := range b.icons {
		if icon != 0 {
			shellUser.NewProc("DestroyIcon").Call(icon)
		}
	}
}
func (b *taskbar) setupPreviews() {
	b.custom, b.cached = false, false
	for _, p := range []*windows.LazyProc{setAttribute, invalidateImages, setThumbnail, setPeek, createDIB, deleteBitmap} {
		if p.Find() != nil {
			return
		}
	}
	// If custom previews are unavailable, leave the standard Windows view.
	assign := func(attr uintptr, val int32) bool {
		hr, _, _ := setAttribute.Call(b.hwnd, attr, uintptr(unsafe.Pointer(&val)), unsafe.Sizeof(val))
		return hr == 0
	}
	if !assign(hasIconic, 1) {
		return
	}
	if !assign(forceIconic, 1) {
		assign(hasIconic, 0)
		return
	}
	b.custom = true
	invalidateImages.Call(b.hwnd)
}
func (b *taskbar) rememberSize() {
	var r struct{ left, top, right, bottom int32 }
	ok, _, _ := shellUser.NewProc("GetClientRect").Call(b.hwnd, uintptr(unsafe.Pointer(&r)))
	if ok != 0 && r.right > 0 && r.bottom > 0 {
		b.width, b.height = int(r.right), int(r.bottom)
	}
}

func (b *taskbar) sync() {
	raw := []byte(b.store.current())
	next := indicatorFor(raw)
	b.work.configure(raw, next)
	if next == b.clock {
		return
	}
	b.clearResume()
	b.clock = next
	b.refresh()
}
func (b *taskbar) clearResume() {
	killTimer.Call(b.hwnd, clockTimerID)
	b.pending = 0
	b.resumeWindow.receive(reminderPlan{})
}

// Use a Windows timer because WebView throttles javascript when minimized.
// Keep the same ID until the view acknowledges this particular stopped lap.
func (b *taskbar) watchReturn(now int64) {
	c := b.clock
	if !c.canAsk(now) {
		b.clearResume()
		return
	}
	var age int64
	var ok bool
	delay := int64(500)
	if b.pending == 0 {
		if c.resume.Until == 0 {
			age, ok = sessionIdleAge()
		} else {
			delay = min(int64(60000), c.resume.Until-now)
		}
		if c.askDue(now, age, ok) {
			b.resumeSeq++
			b.pending = b.resumeSeq
		}
	}
	if b.pending != 0 {
		if b.resumeWindow.plan.ID == b.pending {
			if c.deadline == 0 {
				killTimer.Call(b.hwnd, clockTimerID)
				return
			}
			delay = 60000
		} else {
			data, _ := json.Marshal(c.resume)
			b.resumeWindow.eval(fmt.Sprintf("window.askResume?.(%d,%s)", b.pending, data))
			delay = 1000
		}
	}
	if c.deadline > now {
		delay = min(delay, c.deadline-now)
	}
	setTimer.Call(b.hwnd, clockTimerID, uintptr(max(int64(20), delay)), 0)
}

func (b *taskbar) showResume(id int) {
	if id <= 0 || id != b.pending || !b.clock.canAsk(time.Now().UnixMilli()) {
		return
	}
	end := time.UnixMilli(b.clock.resume.End).Format("3:04:05 PM")
	b.resumeWindow.receive(reminderPlan{ID: id, Title: "Resume the clock?", Project: "Stopped at " + end + ". Yes starts a new lap now.\r\nExit project lets you review your laps before saving."})
}

func (b *taskbar) refresh() {
	if b.clock.phase == timing && (b.clock.limit > 0 || b.clock.deadline > 0) {
		var age int64
		var ok bool
		if b.clock.limit > 0 {
			age, ok = sessionIdleAge()
		}
		if stop := b.store.checkIdle(b.clock, time.Now().UnixMilli(), age, ok); stop != nil {
			b.sync()
			return
		}
	}
	now := time.Now().UnixMilli()
	if b.clock.phase == stopped {
		b.watchReturn(now)
	} else if b.clock.phase == timing {
		// Align the next notification to the lap's second boundary.
		delay := 1000 - max(int64(0), now-b.clock.started)%1000
		if b.clock.deadline > now {
			delay = min(delay, b.clock.deadline-now)
		}
		setTimer.Call(b.hwnd, clockTimerID, uintptr(max(int64(20), delay)), 0)
	}
	next := b.clock.frame(now)
	if next == b.shown {
		return
	}
	b.shown = next
	b.setTitle(next.title())
	b.tray.update(next)
	// Once invalidated, wait until DWM actually requests a replacement.
	if b.custom && b.cached {
		b.cached = false
		hr, _, _ := invalidateImages.Call(b.hwnd)
		if hr != 0 {
			b.cached = true
		}
	}
}

// BITMAPINFOHEADER followed by room for the first RGBQUAD in BITMAPINFO.
type bitmapInfo struct {
	size                                    uint32
	width, height                           int32
	planes, bpp                             uint16
	compression, imageSize                  uint32
	xPixelsPerMeter, yPixelsPerMeter        int32
	colorsUsed, colorsImportant, firstColor uint32
}

func (b *taskbar) provideBitmap(w, h int, peek bool) bool {
	img := renderPreview(b.clock.frame(time.Now().UnixMilli()), w, h, peek)
	if img == nil {
		return false
	}
	// BI_RGB, 32 bpp, negative height for top-down rows.
	info := bitmapInfo{size: 40, width: int32(img.Bounds().Dx()), height: -int32(img.Bounds().Dy()), planes: 1, bpp: 32, imageSize: uint32(len(img.Pix))}
	var pixels unsafe.Pointer
	handle, _, _ := createDIB.Call(0, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if handle == 0 {
		return false
	}
	defer deleteBitmap.Call(handle)
	if pixels == nil {
		return false
	}
	writeBGRA(unsafe.Slice((*byte)(pixels), len(img.Pix)), img)
	var hr uintptr
	if peek {
		hr, _, _ = setPeek.Call(b.hwnd, handle, 0, 0)
	} else {
		hr, _, _ = setThumbnail.Call(b.hwnd, handle, 0)
	}
	if hr == 0 {
		b.cached = true
	}
	return hr == 0
}
func (b *taskbar) message(msg, wp, lp uintptr) bool {
	if b.trayMessage(msg, wp, lp) {
		return true
	}
	switch msg {
	case wmTimer:
		if wp == workTimerID {
			b.work.poll()
			return true
		}
		if wp == reminderTimerID {
			if b.clock.phase == timing && b.clock.deadline > 0 && b.clock.deadline <= time.Now().UnixMilli() {
				b.refresh()
			}
			b.reminders.wake(false)
			return true
		}
		if wp == clockTimerID {
			b.refresh()
			return true
		}
	case wmTimeChange, wmPowerBroadcast:
		if b.clock.phase == timing || b.clock.phase == stopped {
			b.refresh()
			if msg == wmPowerBroadcast && wp == 4 && b.clock.phase == timing && b.clock.limit > 0 { // PBT_APMSUSPEND
				b.store.markSuspend(b.clock)
			}
		}
		b.reminders.wake(true)
		b.work.poll()
	case 6: // WM_ACTIVATE
		if wp&65535 != 0 {
			b.reminders.hide()
			b.resumeWindow.hide()
		}
	case wmDWMCompositionChanged:
		b.setupPreviews()
	case wmSize:
		if wp != 1 {
			b.rememberSize()
		} // retain the restored size on minimize
	case wmDWMSendIconicThumbnail:
		// Width is in the high word for this DWM message.
		return b.custom && b.provideBitmap(int(lp>>16&65535), int(lp&65535), false)
	case wmDWMSendIconicLivePreviewBitmap:
		return b.custom && b.provideBitmap(b.width, b.height, true)
	case wmDestroy:
		b.reminders.stop()
		b.work.stop()
		b.resumeWindow.stop()
		killTimer.Call(b.hwnd, clockTimerID)
	}
	return false
}
