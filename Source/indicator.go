package main

import (
	"encoding/json"
	"fmt"
)

// This model never retains the project name, notes or pay. Only successful
// saves and the initial file on disk can change the clock shown by Windows.
type lapIndicator struct {
	phase    string
	started  int64
	deadline int64
	length   int64
	limit    int
	project  int
	index    int
	resume   resumeTarget
}
type taskbarFrame struct{ phase, clock string }

const (
	idle     = "Idle"
	ready    = "Ready"
	timing   = "Running"
	stopped  = "Last lap"
	appTitle = "Lapdesk 3.0.3"
)

func indicatorFor(data []byte) lapIndicator {
	var snapshot struct {
		Open         *int
		IdleMinutes  *int
		ResumePrompt *bool
		Profiles     []struct {
			Task        *struct{ DueAt int64 }
			CompletedAt int64
			Archived    bool
		}
		Laps []struct {
			P            int
			S            int64
			E            *int64
			Draft        bool
			IdleStop     int
			DeadlineStop bool
			ReviewIdle   bool
			ResumeAt     int64
		}
	}
	if json.Unmarshal(data, &snapshot) != nil || snapshot.Open == nil {
		return lapIndicator{phase: idle}
	}
	result := lapIndicator{phase: ready}
	for i := len(snapshot.Laps) - 1; i >= 0; i-- {
		lap := snapshot.Laps[i]
		if lap.P != *snapshot.Open {
			continue
		}
		if lap.E == nil {
			clock := lapIndicator{phase: timing, started: lap.S, project: lap.P, index: i, limit: idleMinutes(snapshot.IdleMinutes)}
			if lap.P >= 0 && lap.P < len(snapshot.Profiles) {
				if task := snapshot.Profiles[lap.P].Task; task != nil && task.DueAt > lap.S {
					clock.deadline = task.DueAt
				}
			}
			return clock
		}
		if lap.Draft && result.phase == ready {
			result = lapIndicator{phase: stopped, length: *lap.E - lap.S}
			if i == len(snapshot.Laps)-1 && lap.IdleStop > 0 && !lap.ReviewIdle && !lap.DeadlineStop &&
				idleMinutes(snapshot.IdleMinutes) > 0 && (snapshot.ResumePrompt == nil || *snapshot.ResumePrompt) &&
				lap.P >= 0 && lap.P < len(snapshot.Profiles) && result.length > 0 {
				profile := snapshot.Profiles[lap.P]
				if !profile.Archived && profile.CompletedAt == 0 {
					result.resume = resumeTarget{idleStop{lap.P, i, lap.S, *lap.E, lap.IdleStop}, lap.ResumeAt}
					if profile.Task != nil {
						result.deadline = profile.Task.DueAt
					}
				}
			}
		}
	}
	return result
}

// Recompute from the original start instant on every tick, even if the
// message loop was delayed, Windows slept or the WebView was minimized.
func (i lapIndicator) frame(now int64) taskbarFrame {
	ms := i.length
	if i.phase == timing {
		if i.deadline > 0 {
			now = min(now, i.deadline)
		}
		ms = now - i.started
	}
	seconds := max(int64(0), ms) / 1000
	return taskbarFrame{i.phase, fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)}
}

func (f taskbarFrame) title() string {
	switch f.phase {
	case timing:
		return f.clock + "  •  " + appTitle
	case stopped:
		return f.clock + "  •  Last lap  •  " + appTitle
	case ready:
		return appTitle + "  •  Ready"
	default:
		return appTitle + "  •  Project timer"
	}
}
