package main

import (
	"image"
	"image/png"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// Run on an isolated Windows worker. Print only the dialog created by
// this test. No desktop, browser windows or user records are captured.
func captureDialog(t *testing.T, dialog *reminderWindow, path string) {
	t.Helper()
	hwnd := dialog.popup
	if hwnd == 0 {
		t.Fatal("missing dialog")
	}
	defer dialog.hide()
	checkReminderText(t, dialog)
	// The initial ShowWindow can return before the dialog or its child
	// buttons have received their first paint messages.
	peek := shellUser.NewProc("PeekMessageW")
	dispatch := shellUser.NewProc("DispatchMessageW")
	var msg [8]uintptr
	for end := time.Now().Add(600 * time.Millisecond); time.Now().Before(end); {
		present, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), hwnd, 0, 0, 1)
		if present != 0 {
			dispatch.Call(uintptr(unsafe.Pointer(&msg)))
		} else {
			time.Sleep(10 * time.Millisecond)
		}
	}
	shellUser.NewProc("RedrawWindow").Call(hwnd, 0, 0, 0x585)
	dwm.NewProc("DwmFlush").Call()
	snapshot(t, hwnd, path, "GetWindowRect", 2)
	snapshot(t, hwnd, path[:len(path)-4]+"-client.png", "GetClientRect", 1)
}

func snapshot(t *testing.T, hwnd uintptr, path, rectAPI string, flags uintptr) {
	var rect struct{ left, top, right, bottom int32 }
	ok, _, _ := shellUser.NewProc(rectAPI).Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	w, h := int(rect.right-rect.left), int(rect.bottom-rect.top)
	if ok == 0 || w < 100 || h < 60 || w > 1600 || h > 1000 {
		t.Fatal("unexpected bounds", w, h)
	}
	dc, _, _ := gdi.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		t.Fatal("memory DC unavailable")
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	info := bitmapInfo{size: 40, width: int32(w), height: -int32(h), planes: 1, bpp: 32}
	var pixels unsafe.Pointer
	bitmap, _, _ := createDIB.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 || pixels == nil {
		t.Fatal("bitmap unavailable")
	}
	defer deleteBitmap.Call(bitmap)
	selectObject := gdi.NewProc("SelectObject")
	old, _, _ := selectObject.Call(dc, bitmap)
	defer selectObject.Call(dc, old)
	ok, _, _ = shellUser.NewProc("PrintWindow").Call(hwnd, dc, flags)
	if ok == 0 {
		t.Fatal("PrintWindow failed")
	}
	gdi.NewProc("GdiFlush").Call()
	frame := image.NewRGBA(image.Rect(0, 0, w, h))
	dib := unsafe.Slice((*byte)(pixels), len(frame.Pix))
	// Win32 returns opaque BGRX pixels.
	for i := 0; i < len(dib); i += 4 {
		frame.Pix[i], frame.Pix[i+1], frame.Pix[i+2], frame.Pix[i+3] = dib[i+2], dib[i+1], dib[i], 255
	}
	f, err := os.Create(path)
	check(t, err)
	check(t, png.Encode(f, frame))
	check(t, f.Close())
}

func TestCaptureLapdeskPrompts(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd, _, err := shellUser.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(ptr("STATIC"))),
		uintptr(unsafe.Pointer(ptr("Lapdesk sample"))), 0xcf0000, 10, 10, 480, 460, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer shellUser.NewProc("DestroyWindow").Call(hwnd)
	noop := func(string) {}
	b := &taskbar{hwnd: hwnd, pending: 1}
	b.resumeWindow.kind = resumeNotice
	b.resumeWindow.init(hwnd, noop)
	stop := time.Date(2026, 11, 4, 9, 21, 0, 0, time.Local).UnixMilli()
	b.clock = lapIndicator{phase: stopped, resume: resumeTarget{idleStop{0, 1, stop - 660000, stop, 5}, 0}}
	b.showResume(1)
	captureDialog(t, &b.resumeWindow, "../windows-resume.png")

	// An in-memory tab presence and elapsed interval trigger the same
	// work reminder as the installed companion, without any browser data.
	b.work.init(hwnd, noop)
	b.work.settings = workSettings{mode: "extension", minutes: 30, eligible: true}
	b.work.receiver = &companion{sessions: map[string]presence{"sample": {seen: time.Now(), open: true}}}
	b.work.schedule.next = 1
	b.work.poll()
	captureDialog(t, &b.work.window, "../windows-work.png")
	for i, dialog := range []*reminderWindow{&b.resumeWindow, &b.work.window} {
		dialog.showDialog(dialogTemplate(false, dialog.kind, 15))
		captureDialog(t, dialog, []string{"../windows-resume-large.png", "../windows-work-large.png"}[i])
	}
}
