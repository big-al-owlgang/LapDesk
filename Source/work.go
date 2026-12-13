package main

import (
	"encoding/json"
	"regexp"
	"strings"
)

const defaultWorkMinutes = 30

type workSettings struct {
	mode     string
	minutes  int
	eligible bool
	deadline int64
}

// Work prompts are independent of idle detection. A pending return
// prompt or a decision to review the entry takes priority.
func workPreferences(raw []byte, clock lapIndicator) workSettings {
	var cfg struct {
		DAMode     string
		DAInterval int
		Open       *int
		Profiles   []struct {
			CompletedAt int64
			Task        *struct{ DueAt int64 }
		}
		Laps []struct{ Draft, ReviewIdle, DeadlineStop bool }
	}
	if json.Unmarshal(raw, &cfg) != nil || (cfg.DAMode != "titles" && cfg.DAMode != "extension") {
		return workSettings{}
	}
	if cfg.DAInterval < 1 || cfg.DAInterval > 1440 {
		cfg.DAInterval = defaultWorkMinutes
	}
	settings := workSettings{mode: cfg.DAMode, minutes: cfg.DAInterval, eligible: clock.phase != timing && clock.resume.Minutes == 0}
	if cfg.Open != nil {
		p := *cfg.Open
		if p < 0 || p >= len(cfg.Profiles) || cfg.Profiles[p].CompletedAt != 0 {
			settings.eligible = false
		}
		if settings.eligible && cfg.Profiles[p].Task != nil {
			settings.deadline = cfg.Profiles[p].Task.DueAt
		}
		if n := len(cfg.Laps); n > 0 {
			last := cfg.Laps[n-1]
			if last.Draft && (last.ReviewIdle || last.DeadlineStop) {
				settings.eligible = false
			}
		}
	}
	return settings
}

// A title match is an optional hint. It must never begin or end paid time.
var siteName = regexp.MustCompile(`(?i)\bdata[ ]?annotation\b`)

func matchesDA(browser, title string) bool {
	switch strings.ToLower(browser) {
	case "chrome.exe", "msedge.exe", "firefox.exe", "brave.exe", "opera.exe", "vivaldi.exe", "chromium.exe", "librewolf.exe", "zen.exe":
		return siteName.MatchString(title)
	}
	return false
}

type workSchedule struct {
	next   int64
	active bool
}

func (s *workSchedule) step(now int64, minutes int, detected bool) bool {
	if !detected {
		*s = workSchedule{}
		return false
	}
	if s.next == 0 {
		s.next = now + int64(minutes)*60000
	}
	if now >= s.next {
		s.active = true
	}
	return s.active
}
func (s *workSchedule) answered(now int64, minutes int) {
	*s = workSchedule{next: now + int64(minutes)*60000}
}
