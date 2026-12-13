package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func deadlineExample(deadline int64, idle int) []byte {
	s := strings.Replace(working, "{\"version\":2", fmt.Sprintf("{\"version\":2,\"idleMinutes\":%d", idle), 1)
	s = strings.Replace(s, "\"rate\":3000", fmt.Sprintf("\"rate\":3000,\"task\":{\"acceptedAt\":123,\"dueAt\":%d}", deadline), 1)
	return []byte(s)
}
func TestDeadlineStop(t *testing.T) {
	for _, c := range []struct {
		due, now, age, want int64
		idle                int
		inputOK             bool
		cause               string
	}{
		{240000, 999999, 0, 240000, 0, false, "deadline"},
		{360000, 360000, 0, 360000, 5, false, "deadline"},
		{240000, 800000, 800000, 240000, 5, true, "deadline"},
		{360000, 800000, 800000, 360000, 5, true, "deadline"},
		{550000, 800000, 800000, 360000, 5, true, "idle"},
		{550000, 800000, 0, 550000, 5, true, "deadline"},
	} {
		s, err := openStorage(t.TempDir())
		check(t, err)
		old := deadlineExample(c.due, c.idle)
		check(t, s.save(old, false))
		clock := indicatorFor(old)
		if clock.deadline != c.due || clock.frame(c.now).clock != clock.frame(c.due).clock {
			t.Fatal(clock)
		}
		if e := s.checkIdle(clock, c.due-1, 0, true); e != nil {
			t.Fatal("early", e)
		}
		e := s.checkIdle(clock, c.now, c.age, c.inputOK)
		if e == nil || e.End != c.want || (e.Minutes == 0) != (c.cause == "deadline") {
			t.Fatal(c, e)
		}
		if s.checkIdle(clock, c.now+1234, 0, true) != nil {
			t.Fatal("duplicate stop")
		}
		// An older in-flight note save must not revive a timed-out lap.
		notes := strings.Replace(string(old), "draft text", "updated", 1)
		merged, err := s.saveFromView([]byte(notes), false, -1)
		check(t, err)
		if merged == nil || merged.End != c.want {
			t.Fatal("race with notes", merged)
		}
		s.backup(time.Now())
		copies, err := s.copies()
		check(t, err)
		snapshot, err := s.loadCopy(copies[0])
		check(t, err)
		reopened, err := openStorage(filepath.Dir(s.file))
		check(t, err)
		var data struct {
			Laps []struct {
				E                   int64
				Draft, DeadlineStop bool
				IdleStop            int
			}
			Open     *int
			Profiles []struct {
				Notes string
				Task  struct{ DueAt int64 }
			}
			Log []any
		}
		check(t, json.Unmarshal([]byte(reopened.current()), &data))
		if snapshot != reopened.current() || data.Open == nil || *data.Open != 0 || len(data.Log) != 0 || data.Profiles[0].Notes != "updated" || data.Profiles[0].Task.DueAt != c.due || len(data.Laps) != 2 {
			t.Fatal("changed other data", data)
		}
		lap := data.Laps[1]
		if lap.E != c.want || !lap.Draft || lap.DeadlineStop != (c.cause == "deadline") || lap.IdleStop != e.Minutes || !strings.Contains(reopened.exitWarning(), "still open") {
			t.Fatal("stop", lap)
		}
	}
}
func TestDeadlineAfterSuspend(t *testing.T) {
	for _, deadline := range []int64{400000, 620000} {
		s, err := openStorage(t.TempDir())
		check(t, err)
		old := deadlineExample(deadline, 5)
		check(t, s.save(old, false))
		clock := indicatorFor(old)
		s.checkIdle(clock, 300000, 60000, true)
		s.markSuspend(clock)
		got := s.checkIdle(clock, 999999, 0, true)
		if got == nil || got.End != min(deadline, int64(540000)) {
			t.Fatal(got)
		}
	}
}
func TestReminderScheduleAndTemplate(t *testing.T) {
	for _, c := range []struct {
		next  int64
		delay uintptr
	}{{0, 0}, {90, 1000}, {101, 20}, {4500, 4400}, {120400, 60000}} {
		if d := (reminderPlan{Next: c.next}).delay(100); d != c.delay {
			t.Fatal(c, d)
		}
	}
	for _, tc := range []struct {
		kind   dialogKind
		snooze bool
		count  int
	}{{taskNotice, true, 4}, {taskNotice, false, 3}, {resumeNotice, false, 5}, {workNotice, false, 4}} {
		b := reminderTemplate(tc.snooze, tc.kind)
		n := int(binary.LittleEndian.Uint16(b[8:]))
		if n != tc.count {
			t.Fatal(n)
		}
		i := 22
		str := func() {
			for binary.LittleEndian.Uint16(b[i:]) != 0 {
				i += 2
			}
			i += 2
		}
		str()
		i += 2
		str()
		for j := 0; j < n; j++ {
			i = (i + 3) &^ 3
			if binary.LittleEndian.Uint16(b[i+18:]) != 65535 {
				t.Fatal("misaligned control")
			}
			i += 22
			str()
			i += 2
		}
		if i != len(b) {
			t.Fatal("dialog template length")
		}
	}
}

func TestPendingAtClose(t *testing.T) {
	for _, tc := range []struct {
		profile string
		want    bool
	}{
		{"{}", false},
		{"{\"task\":{\"dueAt\":123}}", false},
		{"{\"task\":{\"dueAt\":124}}", true},
		{"{\"task\":{\"dueAt\":124},\"completedAt\":100}", false},
		{"{\"task\":{\"dueAt\":124},\"archived\":true}", false},
	} {
		if hasFutureTasks([]byte("{\"profiles\":[{},"+tc.profile+"]}"), 123) != tc.want {
			t.Fatal(tc)
		}
	}
}
