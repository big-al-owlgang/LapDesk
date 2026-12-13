package main

import "testing"

func TestWindowFitsWorkArea(t *testing.T) {
	for _, r := range []screenRect{{0, 0, 1920, 1040}, {0, 0, 1024, 558}, {48, 0, 1280, 720}, {0, 42, 800, 600}, {0, 0, 420, 355}, {-90, 0, 1350, 880}} {
		x, y, w, h := r.initialWindow()
		if w > 1110 || h > 780 || x < int(r.left) || y < int(r.top) || x+w > int(r.right) || y+h > int(r.bottom) ||
			w != min(1110, int(r.right-r.left)) || h != min(780, int(r.bottom-r.top)) {
			t.Fatalf("window %d,%d %dx%d outside %+v", x, y, w, h, r)
		}
	}
	r := screenRect{0, 40, 1024, 590}
	x, y := r.reminderOrigin(470, 335, true)
	a, b := r.reminderOrigin(470, 265, false)
	if x+470 > a || y+335 > r.bottom || a+470 > r.right || b < r.top {
		t.Fatal("native reminders overlap or extend beyond desktop")
	}
}
