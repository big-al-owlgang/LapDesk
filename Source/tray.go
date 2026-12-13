package main

import (
	"encoding/json"
	"unicode/utf16"
)

// NOTIFYICONDATAW for the 64-bit Windows build. GUID and balloon fields
// are unused. The shell identifies our icon by the app window and icon ID.
type trayData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	Balloon             uintptr
}

func minimizeToTray(raw []byte) bool {
	var prefs struct{ Tray *bool }
	return json.Unmarshal(raw, &prefs) == nil && (prefs.Tray == nil || *prefs.Tray)
}
func (d *trayData) tooltip(frame taskbarFrame) {
	clear(d.Tip[:])
	copy(d.Tip[:len(d.Tip)-1], utf16.Encode([]rune(frame.title()+"  •  Click to open")))
}
