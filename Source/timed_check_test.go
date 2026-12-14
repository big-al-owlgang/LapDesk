package main

import "testing"

func TestTabSwitchRepro(t *testing.T) {
	var s workSchedule
	const min = 60000
	fired, detectedMS := 0, 0
	for now := 0; now <= 2*60*min; now += 5000 {
		visible := now == 0 || now%(10*min) != 0
		if visible {
			detectedMS += 5000
		}
		if s.step(int64(now), 30, visible) {
			fired++
			s.answered(int64(now), 30)
		}
	}
	t.Logf("2h open, missed one title check every ten minutes, visible > %dm, prompts=%d", detectedMS/min, fired)
	if fired != 3 {
		t.Error("switching tabs for 5 seconds perpetually postpones reminders")
	}
}

func TestBriefAndExtendedSignalLoss(t *testing.T) {
	var s workSchedule
	if s.step(1000, 1, true) || s.step(31000, 1, false) || s.step(40000, 1, false) {
		t.Fatal("asked before a full minute")
	}
	if s.progress(40000) != " Wait paused with 30s left." {
		t.Fatal(s.progress(40000))
	}
	if s.step(41000, 1, true) || s.next != 71000 || s.step(70999, 1, true) {
		t.Fatal("lost countdown on short gap", s)
	}
	if s.step(71000, 1, false) || !s.step(76000, 1, true) {
		t.Fatal("sent while missing or lost due reminder")
	}
	s.answered(78000, 1)
	if s.step(137999, 1, true) || !s.step(138000, 1, true) {
		t.Fatal("Ask later did not wait a full interval")
	}
	if s.step(138001, 1, false) || s.step(198001, 1, false) || s != (workSchedule{}) {
		t.Fatal("kept stale progress during long gap", s)
	}
	if s.step(223000, 1, true) || s.next != 283000 {
		t.Fatal("old session carried over", s)
	}
	s.step(224000, 1, false)
	if s.step(350000, 1, true) || s.next != 410000 {
		t.Fatal("long absence without polls did not clear progress")
	}
	if s.step(200000, 1, true) || s.next != 260000 {
		t.Fatal("clock moving backwards postponed the next prompt for too long")
	}
}
func TestDetectionScope(t *testing.T) {
	for _, title := range []string{"Data\u00a0Annotation • Projects", "Tasks | DATAANNOTATION", "DataAnnotationTech — Work", "app.dataannotation.tech — Chromium"} {
		if !matchesDA("chrome.exe", title) {
			t.Errorf("missed %q", title)
		}
	}
	for _, title := range []string{"SomeDataAnnotation", "Data annotations", "Tasks | Unrelated", "Projects", "DA"} {
		if matchesDA("msedge.exe", title) {
			t.Errorf("overbroad title match %q", title)
		}
	}
	for _, s := range []string{`{"daMode":"off"}`, `{"daMode":"other"}`, `{}`} {
		if workPreferences([]byte(s), lapIndicator{phase: idle}).mode != "" {
			t.Error("detection without opt-in", s)
		}
	}
}
