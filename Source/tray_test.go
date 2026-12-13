package main

import (
	"strings"
	"testing"
	"unicode/utf16"
	"unsafe"
)

func TestTrayLayoutAndPrivacy(t *testing.T) {
	var d trayData
	if unsafe.Sizeof(uintptr(0)) == 8 && (unsafe.Sizeof(d) != 976 || unsafe.Offsetof(d.Tip) != 40 || unsafe.Offsetof(d.Version) != 816 || unsafe.Offsetof(d.Balloon) != 968) {
		t.Fatalf("unexpected notification area data layout %d", unsafe.Sizeof(d))
	}
	for _, s := range []struct {
		raw  string
		want bool
	}{
		{working, true}, {"{}", true}, {"{\"tray\":false}", false}, {"{\"tray\":true}", true}, {"bad", false},
	} {
		if minimizeToTray([]byte(s.raw)) != s.want {
			t.Error(s.raw)
		}
	}
	c := indicatorFor(deadlineExample(240000, 0))
	d.tooltip(c.frame(260000))
	tip := string(utf16.Decode(d.Tip[:]))
	if !strings.Contains(tip, "00:03:00") || strings.Contains(tip, "Review") || strings.Contains(tip, "draft text") {
		t.Fatal("Unexpected tooltip", tip)
	}
	d.tooltip(taskbarFrame{idle, "00:00:00"})
	if strings.Contains(string(utf16.Decode(d.Tip[:])), "03:00") {
		t.Fatal("stale tooltip")
	}
}
