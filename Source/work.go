package main

import (
	"encoding/json"
	"fmt"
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
var siteName = regexp.MustCompile(`(?i)\bdata[\s\p{Zs}]*annotation(?:tech)?\b`)

func matchesDA(browser, title string) bool {
	switch strings.ToLower(browser) {
	case "chrome.exe", "msedge.exe", "firefox.exe", "brave.exe", "opera.exe", "vivaldi.exe", "chromium.exe", "librewolf.exe", "zen.exe":
		return siteName.MatchString(title)
	}
	return false
}

type workSchedule struct {
	next, missingSince int64
}

func (s *workSchedule) step(now int64, minutes int, detected bool) bool {
	interval := int64(minutes) * 60000
	// One window title only represents the selected tab. Pause the wait
	// across short gaps instead of losing all progress at each tab switch.
	// A full interval without a signal ends this session. Never ask on a miss.
	if s.missingSince != 0 && (now < s.missingSince || now-s.missingSince >= interval) {
		*s = workSchedule{}
	}
	if !detected {
		if s.next != 0 && s.missingSince == 0 {
			s.missingSince = now
		}
		return false
	}
	if s.missingSince != 0 {
		s.next += now - s.missingSince
		s.missingSince = 0
	}
	if s.next == 0 || s.next-now > interval {
		s.next = now + interval
	}
	return now >= s.next
}
func (s *workSchedule) answered(now int64, minutes int) {
	*s = workSchedule{next: now + int64(minutes)*60000}
}

func (s workSchedule) progress(now int64) string {
	if s.next == 0 {
		return ""
	}
	if s.missingSince != 0 {
		return " Wait paused with " + workWait(s.next-s.missingSince) + " left."
	}
	if now >= s.next {
		return " Reminder due now."
	}
	return " Next reminder in about " + workWait(s.next-now) + "."
}

func workWait(ms int64) string {
	seconds := (max(ms, int64(0)) + 999) / 1000
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
}
