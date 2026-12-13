package main

import (
	"encoding/json"
	"strconv"
)

// The Windows call reports one 32-bit tick count, measured in milliseconds
// since boot. Unsigned subtraction handles crossing the 49.7-day boundary.
// Ignore inconsistent samples (for example an input tick in the future).
func inputAge(bootMS int64, last uint32) (int64, bool) {
	delta := uint32(bootMS) - last
	if bootMS < 0 || int64(delta) > bootMS || delta > 1<<31 {
		return 0, false
	}
	return int64(delta), true
}

const defaultIdleMinutes = 5
const maxIdleMinutes = 1440

func idleMinutes(setting *int) int {
	if setting == nil {
		return defaultIdleMinutes
	}
	if *setting < 0 || *setting > maxIdleMinutes {
		return 0
	}
	return *setting
}

type idlePeriod struct {
	last     int64
	deadline int64
}

// Restrict inactivity to the current lap, including on a restored timer.
// Recompute from the system's input age, never from a count of timer ticks.
func (i lapIndicator) idlePeriod(now, age int64) (idlePeriod, bool) {
	if i.phase != timing || i.limit < 1 || i.limit > maxIdleMinutes || age < 0 || i.started <= 0 || now < i.started {
		return idlePeriod{}, false
	}
	last := max(i.started, now-age)
	deadline := last + int64(i.limit)*60_000
	return idlePeriod{last, deadline}, now >= deadline
}

// This is the complete notification. It contains the lap identity, its
// stop time and its configured limit. Zero minutes denotes task expiry. No input events go into the data file.
type idleStop struct {
	Project int   `json:"p"`
	Index   int   `json:"i"`
	Start   int64 `json:"s"`
	End     int64 `json:"e"`
	Minutes int   `json:"minutes"`
}
type idleStatus struct {
	Stop  *idleStop `json:"stop,omitempty"`
	Issue string    `json:"issue,omitempty"`
}

// Only a persisted inactivity stop can arm a prompt. Until distinguishes a
// snoozed question from the previous one about the same stopped draft.
type resumeTarget struct {
	idleStop
	Until int64 `json:"until"`
}

func (c lapIndicator) canAsk(now int64) bool {
	return c.phase == stopped && c.resume.Minutes > 0 && (c.deadline == 0 || now < c.deadline)
}

func (c lapIndicator) askDue(now, age int64, ok bool) bool {
	if !c.canAsk(now) || now < c.resume.End {
		return false
	}
	if c.resume.Until > 0 {
		return now >= c.resume.Until
	}
	// This handles an input event that woke the PC or landed between the
	// idle cutoff and the first check of the persisted stop.
	return ok && age >= 0 && age <= now-c.resume.End
}

type idleMonitor struct {
	status    idleStatus
	retry     *idleStop
	watching  lapIndicator
	previous  idlePeriod
	sampledAt int64
	suspended bool
}

// The only background mutation is a Stop on a matching open draft. Keep
// all unrelated fields, including notes, financial entries and extensions.
// If a notes autosave or Stop click was already in flight it may still carry
// the old running lap. Merge our stop rather than letting that write revive it.
func (e *idleStop) merge(data []byte) ([]byte, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	var open *int
	if json.Unmarshal(raw["open"], &open) != nil || open == nil || *open != e.Project {
		return nil, nil
	}
	var laps []json.RawMessage
	if err := json.Unmarshal(raw["laps"], &laps); err != nil {
		return nil, err
	}
	if e.Index < 0 || e.Index >= len(laps) {
		return nil, nil
	}
	var target struct {
		P            int
		S            int64
		Draft        bool
		IdleStop     int
		DeadlineStop bool
		E            *int64
	}
	if err := json.Unmarshal(laps[e.Index], &target); err != nil {
		return nil, err
	}
	if target.P != e.Project || target.S != e.Start || !target.Draft || target.IdleStop != 0 || (target.DeadlineStop && (target.E == nil || *target.E <= e.End)) {
		return nil, nil
	}
	var lap map[string]json.RawMessage
	if err := json.Unmarshal(laps[e.Index], &lap); err != nil {
		return nil, err
	}
	lap["e"] = json.RawMessage(strconv.FormatInt(e.End, 10))
	if e.Minutes == 0 {
		lap["deadlineStop"] = json.RawMessage("true")
	} else {
		delete(lap, "deadlineStop")
		lap["idleStop"] = json.RawMessage(strconv.Itoa(e.Minutes))
	}
	var err error
	laps[e.Index], err = json.Marshal(lap)
	if err != nil {
		return nil, err
	}
	raw["laps"], err = json.Marshal(laps)
	if err != nil {
		return nil, err
	}
	return json.Marshal(raw)
}
func (s *storage) readIdle() idleStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.monitor.status
}

// PBT_APMSUSPEND and the first resume notification make it possible to
// account for a missed deadline even when a key press woke the computer.
func (s *storage) markSuspend(c lapIndicator) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.monitor.watching == c && s.monitor.previous.deadline > 0 {
		s.monitor.suspended = true
	}
}

// The native task timer also works when the idle option is off or the
// system cannot read input age. A delayed tick uses the earlier cutoff.
func (m *idleMonitor) idleCutoff(c lapIndicator, now, age int64, ok bool) *idleStop {
	if c.limit <= 0 || c.limit > maxIdleMinutes {
		return nil
	}
	if m.suspended && m.previous.deadline > 0 && now >= m.previous.deadline {
		age, ok = now-m.previous.last, true
	}
	m.suspended = false
	if !ok || age < 0 || now < c.started {
		m.status.Issue = "Windows could not check inactivity. Use Stop manually until the check recovers."
		m.previous = idlePeriod{}
		return nil
	}
	m.status.Issue = ""
	current, due := c.idlePeriod(now, age)
	// Input can return in the fraction of a second between the deadline
	// and our next tick. Honor the deadline we already observed in that
	// case, without inferring activity across a long gap in sampling.
	if m.previous.deadline > 0 && m.sampledAt < m.previous.deadline && now >= m.previous.deadline &&
		now-m.sampledAt <= 2500 && current.last >= m.previous.deadline {
		current, due = m.previous, true
	}
	m.previous, m.sampledAt = current, now
	if !due {
		return nil
	}
	return &idleStop{c.project, c.index, c.started, current.deadline, c.limit}
}

func (s *storage) checkIdle(c lapIndicator, now, age int64, ok bool) *idleStop {
	if c.phase != timing || (c.deadline <= 0 && (c.limit <= 0 || c.limit > maxIdleMinutes)) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := &s.monitor
	if m.watching != c {
		if m.status.Stop != nil && m.status.Stop.Start == c.started && m.status.Stop.Project == c.project {
			return nil
		}
		*m = idleMonitor{watching: c}
	}
	event := m.retry
	if event == nil {
		event = m.idleCutoff(c, now, age, ok)
		if c.deadline > c.started && now >= c.deadline && (event == nil || event.End >= c.deadline) {
			event = &idleStop{c.project, c.index, c.started, c.deadline, 0}
		}
		if event == nil {
			return nil
		}
	}
	if indicatorFor(s.data) != c {
		return nil
	}
	updated, err := event.merge(s.data)
	if err == nil && updated == nil {
		return nil
	}
	if err == nil {
		err = s.writeLocked(updated, false, -1)
	}
	if err != nil {
		m.retry = event
		m.status.Issue = "Could not save the automatic stop. Retrying. Check your disk space and lap end time."
		return nil
	}
	*m = idleMonitor{status: idleStatus{Stop: event}}
	return event
}

// The view can lag a native idle stop while minimized. Notify it of a
// merged stop as part of the same response that acknowledges its save.
func (s *storage) saveFromView(data []byte, restore bool, clear int) (*idleStop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var merged *idleStop
	m := &s.monitor
	pending := m.status.Stop
	if pending == nil {
		pending = m.retry
	}
	if !restore && pending != nil {
		next, err := pending.merge(data)
		if err != nil {
			return nil, err
		}
		if next != nil {
			data = next
			merged = pending
		}
	}
	if err := s.writeLocked(data, restore, clear); err != nil {
		return nil, err
	}
	if merged != nil {
		*m = idleMonitor{status: idleStatus{Stop: merged}}
	} else if restore || pending != nil || m.watching.phase == timing && indicatorFor(data) != m.watching {
		*m = idleMonitor{}
	}
	return merged, nil
}
