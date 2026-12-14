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
type dialogKind int

const (
	taskNotice dialogKind = iota
	resumeNotice
	workNotice
	testNotice
)

func reminderTemplate(snooze bool, kind dialogKind) []byte {
	return dialogTemplate(snooze, kind, 10)
}

func dialogTemplate(snooze bool, kind dialogKind, points uint16) []byte {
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
	if kind == resumeNotice {
		word(5)
	} else if snooze || kind == workNotice {
		word(4)
	} else {
		word(3)
	}
	word(0)
	word(0)
	// Dialog units scale with the chosen font. Keep four lines of room for
	// instructions, and more space for project names of up to 120 characters.
	const width = 258
	buttonY := uint16(74)
	if kind == taskNotice {
		buttonY = 108
	}
	word(width)
	word(buttonY + 32)
	word(0)
	word(0)
	if kind == resumeNotice {
		str("Lapdesk · Inactivity")
	} else if kind == workNotice || kind == testNotice {
		str("Lapdesk · Work reminder")
	} else {
		str("Lapdesk · Task reminder")
	}
	word(points)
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
	control(0x82, 10, 11, 9, width-22, 15, 0x80, "") // SS_NOPREFIX
	// SS_EDITCONTROL wraps at words, including long, unbroken names. The
	// ellipsis style forces even a tall static label onto a single line.
	control(0x82, 11, 11, 26, width-22, buttonY-30, 0x2080, "")
	if kind == resumeNotice {
		// IDCANCEL (2) only snoozes. No default action starts the clock.
		control(0x80, 6, 11, buttonY, 50, 22, 0x10000, "Yes")
		control(0x80, 2, 66, buttonY, 92, 22, 0x10000, "Snooze 2 min")
		control(0x80, 4, 163, buttonY, 84, 22, 0x10000, "Exit project")
		return b
	}
	if kind == workNotice {
		control(0x80, 6, 11, buttonY, 128, 22, 0x10000, "Yes, open Lapdesk")
		control(0x80, 2, 145, buttonY, 102, 22, 0x10000, "Ask later")
		return b
	}
	if snooze {
		control(0x80, 3, 11, buttonY, 122, 22, 0x10000, "Snooze")
	}
	control(0x80, 2, 139, buttonY, 108, 22, 0x10000, "Dismiss")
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
