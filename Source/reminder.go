package main

import (
	"encoding/binary"
	"encoding/json"
	"unicode/utf16"
)

// The view computes the next absolute warning instant from the local task
// records. Windows wakes it at that boundary even if WebView timers are
// throttled. No time, name or other content is sent to a network service.
type reminderPlan struct {
	Next    int64
	ID      int
	Title   string
	Project string
	Snooze  string
}

func (p reminderPlan) delay(now int64) uintptr {
	if p.Next <= 0 {
		return 0
	}
	// Recheck wall time at least once per minute, also after resume.
	if p.Next <= now {
		return 1000
	}
	return uintptr(min(int64(60000), max(int64(20), p.Next-now)))
}

// A modeless dialog, sized in Windows dialog units. Fixed strings only.
// Project text is assigned to a plain static control after creation.
func reminderTemplate(snooze bool) []byte {
	b := make([]byte, 0, 512)
	word := func(x uint16) { b = binary.LittleEndian.AppendUint16(b, x) }
	dword := func(x uint32) { b = binary.LittleEndian.AppendUint32(b, x) }
	str := func(s string) {
		for _, v := range utf16.Encode([]rune(s)) {
			word(v)
		}
		word(0)
	}
	dword(0x80c800c0) // WS_POPUP | WS_CAPTION | WS_SYSMENU | DS_SETFONT | DS_MODALFRAME
	dword(0x88)       // WS_EX_TOOLWINDOW | WS_EX_TOPMOST
	if snooze {
		word(4)
	} else {
		word(3)
	}
	word(0)
	word(0)
	word(240)
	word(104)
	word(0)
	word(0)
	str("Lapdesk · Task reminder")
	word(10)
	str("Segoe UI")
	control := func(class, id, x, y, w, h uint16, style uint32, text string) {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		dword(0x50000000 | style)
		dword(0)
		word(x)
		word(y)
		word(w)
		word(h)
		word(id)
		word(0xffff)
		word(class)
		str(text)
		word(0)
	}
	control(0x82, 10, 11, 9, 218, 17, 0x80, "")    // SS_NOPREFIX
	control(0x82, 11, 11, 28, 218, 38, 0x4080, "") // SS_ENDELLIPSIS
	if snooze {
		control(0x80, 3, 11, 72, 108, 21, 0x10000, "Snooze")
	}
	control(0x80, 2, 128, 72, 101, 21, 0x10000, "Dismiss")
	return b
}

// Closing the program is always available between work sessions. A
// pending task can continue to deliver reminders if the user minimizes.
func hasFutureTasks(data []byte, now int64) bool {
	var state struct {
		Profiles []struct {
			Archived    bool
			CompletedAt int64
			Task        *struct{ DueAt int64 }
		}
	}
	if json.Unmarshal(data, &state) != nil {
		return false
	}
	for _, p := range state.Profiles {
		if !p.Archived && p.CompletedAt == 0 && p.Task != nil && p.Task.DueAt > now {
			return true
		}
	}
	return false
}
