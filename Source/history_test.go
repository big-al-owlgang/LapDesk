package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestProtectedChangeLog(t *testing.T) {
	s, err := openStorage(t.TempDir())
	check(t, err)
	const firstLap = `{"p":0,"s":1000,"e":4000,"manual":true}`
	const editedLap = `{"p":0,"s":1000,"e":5000,"manual":true,"edited":true}`
	const add = `{"kind":"add","recorded":{"time":6000,"offset":-300},"explanation":"Forgot to start","after":{"start":{"time":1000},"end":{"time":4000}}}`
	const edit = `{"kind":"edit","recorded":{"time":7000},"explanation":"Missed one second","before":{"start":{"time":1000},"end":{"time":4000}},"after":{"start":{"time":1000},"end":{"time":5000}}}`
	const remove = `{"kind":"delete","recorded":{"time":8000},"explanation":"Test only","before":{"start":{"time":1000},"end":{"time":5000}}}`
	const history = add + "," + edit
	data := func(lap, logs string) []byte {
		return []byte(fmt.Sprintf(`{"version":2,"projects":["First","Second"],"open":null,"laps":[%s],"profiles":[{"notes":"My notes","lapChanges":[%s]},{}],"log":[{"p":0}]}`, lap, logs))
	}
	reject := func(data []byte, clear int) {
		t.Helper()
		prev := s.current()
		if err := s.saveChanges(data, false, clear); err == nil {
			t.Fatalf("Accepted bad change: %s", data)
		}
		if s.current() != prev {
			t.Fatal("Rejected change damaged prior state")
		}
		checkFile(t, s.file, prev)
	}
	check(t, s.save(data("", ""), false))
	reject(data(firstLap, ""), -1)
	reject(data(editedLap, add), -1)
	reject(data(firstLap, strings.ReplaceAll(add, "Forgot to start", "   ")), -1)
	reject(data(firstLap, strings.ReplaceAll(add, "Forgot to start", strings.Repeat("word ", 301))), -1)
	check(t, s.save(data(firstLap, add), false))
	reject(data(firstLap, strings.ReplaceAll(add, "Forgot to start", "Different")), -1)
	reject(data(firstLap, ""), -1)
	reject(data(editedLap, add), -1)
	check(t, s.save(data(editedLap, history), false))
	reject(data(editedLap, edit), 0)
	reject(data(editedLap, ""), 1)
	reject(data("", ""), 0)
	reject(data(editedLap, edit+","+add), -1)
	check(t, s.save(data("", history+","+remove), false))
	reject(data("", history), -1)
	check(t, s.saveChanges(data("", ""), false, 0))
	checkFile(t, s.file, string(data("", "")))
	check(t, s.save(data(firstLap, strings.ReplaceAll(add, "Forgot to start", strings.Repeat("word ", 300))), false))
}

func TestHistorySurvivesProjectRemoval(t *testing.T) {
	const a = `{"projects":["A","B"],"version":2,"profiles":[{},{"lapChanges":[{"kind":"add","recorded":{"time":3},"explanation":"Added manually","after":{"start":{"time":1},"end":{"time":2}}}]}],"laps":[{"p":1,"s":1,"e":2}]}`
	b := strings.NewReplacer(`"A","B"`, `"B"`, `[{},`, `[`, `"p":1`, `"p":0`).Replace(a)
	check(t, checkHistories([]byte(a), []byte(b), -1))
	if err := checkHistories([]byte(a), []byte(strings.ReplaceAll(b, "Added manually", "Overwritten")), -1); err == nil {
		t.Fatal("Changing another project's explanation was allowed")
	}
}
