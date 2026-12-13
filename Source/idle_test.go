package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const five = 5 * 60 * 1000
const working = `{"version":2,"projects":["Review"],"selected":0,"open":0,"profiles":[{"notes":"draft text","book":{},"rate":3000}],"log":[],"laps":[{"p":0,"s":1000,"e":4000},{"p":0,"s":60000,"draft":true}]}`

func TestIdleSamples(t *testing.T) {
	cases := []struct {
		boot  int64
		last  uint32
		age   int64
		valid bool
	}{
		{360000, 60000, five, true}, {60000, 60000, 0, true}, {60000, 60001, 0, false},
		{(1 << 32) + 5000, ^uint32(0) - 4999, 10000, true},
		{(2 << 32) + 600000, 300000, five, true},
	}
	for _, c := range cases {
		if age, ok := inputAge(c.boot, c.last); age != c.age || ok != c.valid {
			t.Fatalf("%v: %d %v", c, age, ok)
		}
	}
	c := indicatorFor([]byte(working))
	if c.limit != 5 || c.project != 0 || c.index != 1 {
		t.Fatal(c)
	}
	if _, ok := c.idlePeriod(60000+five-1, five+60000); ok {
		t.Fatal("Counted pre-lap inactivity")
	}
	if p, ok := c.idlePeriod(60000+five, five+60000); !ok || p.deadline != 60000+five {
		t.Fatal("Five-minute cutoff", p)
	}
	if p, ok := c.idlePeriod(9000000, 8000000); !ok || p.deadline != 1300000 {
		t.Fatal("Late sample counted extra time", p)
	}
	for _, m := range []int{0, -1, 1441} {
		c.limit = m
		if _, ok := c.idlePeriod(1e9, 1e9); ok {
			t.Fatal("Disabled limit triggered")
		}
	}
	c.limit = 12
	if _, ok := c.idlePeriod(c.started+12*60000-1, 12*60000); ok {
		t.Fatal("Early stop")
	}
	if p, ok := c.idlePeriod(c.started+12*60000, 12*60000); !ok || p.deadline != c.started+12*60000 {
		t.Fatal("Custom limit")
	}
}
func setupIdle(t *testing.T) (*storage, lapIndicator) {
	t.Helper()
	s, err := openStorage(t.TempDir())
	check(t, err)
	check(t, s.save([]byte(working), false))
	return s, indicatorFor(s.data)
}
func verifyIdleLap(t *testing.T, s *storage, end int64, notes string) {
	t.Helper()
	var got struct {
		Open *int
		Laps []struct {
			S, E     int64
			Draft    bool
			IdleStop int
		}
		Profiles []struct{ Notes string }
		Log      []json.RawMessage
	}
	check(t, json.Unmarshal([]byte(s.current()), &got))
	if got.Open == nil || *got.Open != 0 || len(got.Log) != 0 || len(got.Laps) != 2 || got.Profiles[0].Notes != notes {
		t.Fatal("Other state changed", got)
	}
	l := got.Laps[1]
	if l.S != 60000 || l.E != end || !l.Draft || l.IdleStop != 5 || got.Laps[0].E != 4000 {
		t.Fatal("Wrong auto-stop", l)
	}
	if !strings.Contains(s.exitWarning(), "still open") {
		t.Fatal("Project was not locked after stop")
	}
	if clock := indicatorFor([]byte(s.current())); clock.phase != stopped || clock.length != end-60000 {
		t.Fatal(clock)
	}
}
func TestIdleStopAndRecovery(t *testing.T) {
	s, c := setupIdle(t)
	if s.checkIdle(c, 360000, 0, false) != nil || s.readIdle().Issue == "" {
		t.Fatal("Failed input check treated as inactivity")
	}
	if s.checkIdle(c, 370000, 5000, true) != nil || s.readIdle().Issue != "" {
		t.Fatal("Recent input did not reset timer")
	}
	if s.checkIdle(c, 664999, five-1, true) != nil {
		t.Fatal("Too early")
	}
	event := s.checkIdle(c, 665499, five+499, true)
	if event == nil || event.End != 665000 || event.Minutes != 5 {
		t.Fatal(event)
	}
	verifyIdleLap(t, s, 665000, "draft text")
	saved := s.current()
	if s.checkIdle(c, 900000, five+90000, true) != nil || s.current() != saved {
		t.Fatal("Repeated the stop")
	}
	if s.readIdle().Stop == nil || s.readIdle().Stop.End != 665000 {
		t.Fatal("Missing UI notification")
	}
	s.backup(time.Now())
	list, err := s.copies()
	check(t, err)
	copy, err := s.loadCopy(list[0])
	check(t, err)
	if copy != saved {
		t.Fatal("Backup omitted auto-stop")
	}
	reopened, err := openStorage(filepath.Dir(s.file))
	check(t, err)
	verifyIdleLap(t, reopened, 665000, "draft text")
}
func TestIdleInputNearDeadline(t *testing.T) {
	s, c := setupIdle(t)
	s.checkIdle(c, 459800, five-200, true)
	if s.checkIdle(c, 460800, 900, true) != nil {
		t.Fatal("Stopped after input before deadline")
	}
	s.checkIdle(c, 759800, five-100, true)
	if got := s.checkIdle(c, 760800, 600, true); got == nil || got.End != 759900 {
		t.Fatal("Missed return just after deadline", got)
	}
}
func TestIdleRaceAndRetry(t *testing.T) {
	s, c := setupIdle(t)
	path := s.file
	s.file = filepath.Join(t.TempDir(), "missing", "time.json")
	// A regular file used as a parent makes the destination unwritable.
	check(t, os.WriteFile(filepath.Dir(s.file), []byte("test"), 0600))
	if s.checkIdle(c, 400000, five, true) != nil || s.readIdle().Issue == "" || s.current() != working {
		t.Fatal("Missing write failure")
	}
	s.file = path
	e := s.checkIdle(c, 900000, 1000, true)
	if e == nil || e.End != 400000 || s.readIdle().Issue != "" {
		t.Fatal("Retry lost cutoff", e)
	}
	notes := strings.Replace(working, "draft text", "typed during autosave", 1)
	merged, err := s.saveFromView([]byte(notes), false, -1)
	check(t, err)
	if merged == nil || merged.End != 400000 {
		t.Fatal("Stale note save restarted timer")
	}
	verifyIdleLap(t, s, 400000, "typed during autosave")
	lateStop := strings.Replace(notes, `"draft":true`, `"draft":true,"e":880000`, 1)
	merged, err = s.saveFromView([]byte(lateStop), false, -1)
	check(t, err)
	if merged == nil {
		t.Fatal("Stale manual stop changed the cutoff")
	}
	verifyIdleLap(t, s, 400000, "typed during autosave")
	next := s.current()
	check(t, s.save([]byte(next), false))
	if s.readIdle().Stop != nil {
		t.Fatal("Idle notice did not clear after UI sync")
	}
	verifyIdleLap(t, s, 400000, "typed during autosave")
	if s.save([]byte(working), true) == nil || s.current() != next {
		t.Fatal("A restore replaced an open draft")
	}
	closed := strings.Replace(strings.Replace(next, `"open":0`, `"open":null`, 1), `"draft":true`, `"draft":false`, 1)
	check(t, s.save([]byte(closed), false))
	check(t, s.save([]byte(working), true))
	if indicatorFor([]byte(s.current())).phase != timing {
		t.Fatal("Unexpected stale notice across restore")
	}
}

func TestIdleSleep(t *testing.T) {
	s, c := setupIdle(t)
	s.checkIdle(c, 300000, 60000, true)
	s.markSuspend(c)
	if e := s.checkIdle(c, 900000, 0, true); e == nil || e.End != 540000 {
		t.Fatal("Missed cutoff during sleep", e)
	}
	verifyIdleLap(t, s, 540000, "draft text")
	s, c = setupIdle(t)
	s.checkIdle(c, 300000, 60000, true)
	s.markSuspend(c)
	if e := s.checkIdle(c, 400000, 0, true); e != nil {
		t.Fatal("Early wake should reset inactivity")
	}
	if e := s.checkIdle(c, 540000, 140000, true); e != nil {
		t.Fatal("Applied old cutoff after input")
	}
}
