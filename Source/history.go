package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
)

type fixedTime struct {
	Time   int64
	Offset int
}
type span struct{ Start, End fixedTime }
type lapChange struct {
	Kind          string
	Recorded      fixedTime
	Before, After *span
	Explanation   string
	RateChange    *struct {
		Date          string
		Before, After int
	}
}
type changeSet struct {
	Projects []string
	Open     *int
	Version  int
	Profiles []struct{ LapChanges []lapChange }
	Laps     []struct {
		P     int
		S     int64
		E     *int64
		Draft bool
	}
}
type interval struct{ start, end int64 }

func (s *span) valid() bool {
	return s != nil && s.Start.Time > 0 && s.Start.Time < s.End.Time
}
func (s *span) value() interval { return interval{s.Start.Time, s.End.Time} }
func (n lapChange) valid() bool {
	count := len(strings.Fields(n.Explanation))
	if count < 1 || count > 300 || n.Recorded.Time <= 0 {
		return false
	}
	switch n.Kind {
	case "add":
		return n.Before == nil && n.After.valid()
	case "edit":
		return n.Before.valid() && n.After.valid()
	case "delete":
		return n.Before.valid() && n.After == nil
	}
	return false
}
func (s changeSet) notes(i int) []lapChange {
	if i < 0 || i >= len(s.Profiles) {
		return nil
	}
	return s.Profiles[i].LapChanges
}
func (s changeSet) intervals() map[string][]interval {
	m := make(map[string][]interval)
	for _, l := range s.Laps {
		if l.E != nil && !l.Draft {
			name := s.Projects[l.P]
			m[name] = append(m[name], interval{l.S, *l.E})
		}
	}
	return m
}

// Match project names, not array indices. Removing a project renumbers
// later projects but must not change their lap histories.
func checkHistories(old, new []byte, clear int) error {
	var a, b changeSet
	if json.Unmarshal(old, &a) != nil || json.Unmarshal(new, &b) != nil {
		return errors.New("Cannot read lap change logs.")
	}
	if clear >= 0 && (clear >= len(b.Projects) || !reflect.DeepEqual(a.Projects, b.Projects)) {
		return errors.New("Select a project to clear its full change log.")
	}
	owner := make(map[string]int)
	for i, name := range a.Projects {
		owner[name] = i
	}
	oldIntervals, newIntervals := a.intervals(), b.intervals()
	closed := a.Open == nil && b.Open == nil && a.Version == 2 && b.Version == 2 && len(a.Profiles) == len(a.Projects)
	for p, name := range b.Projects {
		previousID, found := owner[name]
		var before []lapChange
		if found {
			before = a.notes(previousID)
		}
		after := b.notes(p)
		if p == clear {
			if len(before) == 0 || len(after) != 0 {
				return errors.New("Only a complete change log can be deleted.")
			}
		} else {
			if len(after) < len(before) || len(after) > len(before)+1 {
				return errors.New("Individual lap notes are protected.")
			}
			for j, entry := range before {
				if !reflect.DeepEqual(entry, after[j]) {
					return errors.New("Previous lap notes cannot be edited.")
				}
			}
		}
		from, to := oldIntervals[name], newIntervals[name]
		if len(after) > len(before) {
			n := after[len(after)-1]
			if !n.valid() || !closed || !found || clear >= 0 {
				return errors.New("A manual lap change requires a valid explanation of up to 300 words.")
			}
			// Replay the logged operation and compare the actual saved times.
			if n.Kind == "add" {
				from = append(from, n.After.value())
			} else {
				at := -1
				for j, r := range from {
					if r == n.Before.value() {
						at = j
						break
					}
				}
				if at < 0 {
					return errors.New("The original lap could not be found.")
				}
				if n.Kind == "edit" {
					from[at] = n.After.value()
				} else {
					from = append(from[:at], from[at+1:]...)
				}
			}
		}
		if closed && found && (len(from) != len(to) || len(to) > 0 && !reflect.DeepEqual(from, to)) {
			return errors.New("Save the lap and its change note together.")
		}
	}
	return nil
}
