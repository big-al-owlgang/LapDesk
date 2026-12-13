package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const pausedEntry = `{"open":0,"daMode":"titles","profiles":[{"task":{"dueAt":900000}}],"laps":[{"p":0,"s":100000,"e":420000,"draft":true,"idleStop":5}]}`

func TestResumeAfterInputOnly(t *testing.T) {
	c := indicatorFor([]byte(pausedEntry))
	if !c.canAsk(420000) || c.askDue(419999, 0, true) || c.askDue(420000, 300000, true) || c.askDue(420500, 0, false) || c.askDue(420500, -1, true) ||
		!c.askDue(420500, 500, true) || !c.askDue(890000, 9000, true) || c.askDue(900000, 0, true) {
		t.Fatal("bad input eligibility", c)
	}
	b, err := json.Marshal(c.resume)
	check(t, err)
	if string(b) != `{"p":0,"i":0,"s":100000,"e":420000,"minutes":5,"until":0}` {
		t.Fatal(string(b))
	}
	c = indicatorFor([]byte(strings.Replace(pausedEntry, `"idleStop":5`, `"idleStop":5,"resumeAt":545000`, 1)))
	if c.askDue(544999, 0, true) || !c.askDue(545000, -1, false) || c.askDue(900000, 0, true) {
		t.Fatal("snooze", c)
	}
}
func TestResumeExclusionsAndWorkPriority(t *testing.T) {
	for _, tc := range []struct {
		before, after string
		resume, work  bool
	}{
		{"", "", true, false},
		{`"open":0`, `"open":null`, false, true},
		{`"draft":true`, `"draft":false`, false, true},
		{`"idleStop":5`, `"idleStop":5,"reviewIdle":true`, false, false},
		{`"idleStop":5`, `"deadlineStop":true`, false, false},
		{`"idleStop":5`, `"idleStop":5,"resumeAt":550000`, true, false},
		{`"open":0`, `"open":0,"resumePrompt":false`, false, true},
		{`"open":0`, `"open":0,"idleMinutes":0`, false, true},
		{`"idleStop":5`, `"idleStop":0`, false, true},
		{`"task":`, `"completedAt":500000,"task":`, false, false},
		{`}]}`, `},{"p":0,"s":440000,"draft":true}]}`, false, false},
		{`}]}`, `},{"p":0,"s":440000,"e":449000,"draft":true}]}`, false, true},
	} {
		raw := []byte(strings.Replace(pausedEntry, tc.before, tc.after, 1))
		clock := indicatorFor(raw)
		cfg := workPreferences(raw, clock)
		if clock.canAsk(510000) != tc.resume || cfg.eligible != tc.work || cfg.minutes != 30 {
			t.Fatal(tc, clock, cfg)
		}
	}
}
func TestWorkSettingsAndSchedule(t *testing.T) {
	if workPreferences([]byte("{}"), lapIndicator{}).mode != "" {
		t.Fatal("browser watch enabled without opt-in")
	}
	for _, mode := range []string{"extension", "titles"} {
		raw := []byte(`{"open":null,"daMode":"` + mode + `","daInterval":9}`)
		if cfg := workPreferences(raw, indicatorFor(raw)); cfg.mode != mode || !cfg.eligible || cfg.minutes != 9 {
			t.Fatal(cfg)
		}
	}
	var s workSchedule
	if s.step(100, 30, true) || s.step(1800099, 30, true) || !s.step(1800100, 30, true) || !s.step(1800101, 30, true) {
		t.Fatal("first", s)
	}
	s.answered(1800110, 30)
	if s.step(3600109, 30, true) || !s.step(3600110, 30, true) || s.step(3600111, 30, false) || s.step(6000000, 30, true) {
		t.Fatal("repeat or cancel", s)
	}
	if !matchesDA("msedge.exe", "DataAnnotation — Work") || !matchesDA("Firefox.EXE", "data annotation | Tasks") ||
		!matchesDA("chrome.exe", "app.dataannotation.tech – Chrome") || matchesDA("editor.exe", "DataAnnotation") ||
		matchesDA("chrome.exe", "SomeDataAnnotations") || matchesDA("chrome.exe", "Unrelated") {
		t.Fatal("title matching")
	}
}
