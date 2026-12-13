package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cleanupState(rows ...string) []byte {
	return []byte(fmt.Sprintf("{\"version\":2,\"projects\":[\"A\",\"B\"],\"profiles\":[{\"notes\":\"sample\"},{\"archived\":true}],\"open\":null,\"laps\":[{\"p\":0,\"s\":99,\"e\":60099}],\"log\":[%s]}", strings.Join(rows, ",")))
}

func cleanupRow(p, when, minutes int, worked bool) string {
	days := []map[string]int{}
	delta := 0
	if worked {
		days = append(days, map[string]int{"minutes": minutes})
		delta = minutes * 100
	}
	row := map[string]any{"p": p, "when": when, "days": days, "reason": "Project saved", "minutes": minutes, "gross": minutes * 100, "tax": minutes * 35, "other": minutes * 25, "deposit": minutes * 60, "change": delta, "taxChange": delta * 35 / 100, "otherChange": delta * 25 / 100, "depositChange": delta * 60 / 100}
	b, _ := json.Marshal(row)
	return string(b)
}

func TestCleanupRecovery(t *testing.T) {
	blank := cleanupRow(0, 1, 0, false)
	worked := cleanupRow(0, 2, 1, true)
	other := cleanupRow(1, 3, 0, false)
	same := cleanupRow(0, 4, 1, false)
	old := cleanupState(blank, worked, other, same, same)
	updated := cleanupState(worked, other, same)
	s, err := openStorage(t.TempDir())
	check(t, err)
	check(t, s.save(old, false))
	s.backup(time.Now().Add(-time.Minute))
	check(t, s.save(updated, false))
	checkFile(t, s.file, string(updated))
	checkFile(t, s.file+".bak", string(old))
	names, err := s.copies()
	check(t, err)
	if len(names) != 2 || !strings.HasPrefix(names[0], "Before-cleanup-") {
		t.Fatal(names)
	}
	copyName := names[0]
	s.backup(time.Now().Add(time.Minute))
	names, err = s.copies()
	check(t, err)
	check(t, s.prune(filepath.Join(s.folder, names[0]), 1, 1))
	names, err = s.copies()
	check(t, err)
	if len(names) != 2 || names[1] != copyName {
		t.Fatal("cleanup snapshot was rotated", names)
	}
	restored, err := s.loadCopy(copyName)
	check(t, err)
	if restored != string(old) {
		t.Fatal("backup differs from original")
	}
	check(t, s.save([]byte(restored), true))
	checkFile(t, s.file, string(old))
	check(t, s.save(cleanupState(blank, worked, same, same), false)) // archived project
	names, err = s.copies()
	check(t, err)
	if len(names) != 3 {
		t.Fatal("previous recovery point replaced", names)
	}
}

func TestCleanupProtectsHistory(t *testing.T) {
	a := cleanupRow(0, 1, 0, false)
	b := cleanupRow(1, 1, 0, false)
	paid := cleanupRow(0, 2, 1, true)
	old := cleanupState(a, b, paid)
	s, err := openStorage(t.TempDir())
	check(t, err)
	check(t, s.save(old, false))
	for _, bad := range [][]byte{
		cleanupState(a, b),
		cleanupState(paid),
		cleanupState(paid, b),
		[]byte(strings.Replace(string(cleanupState(b, paid)), "sample", "changed", 1)),
		[]byte(strings.Replace(string(cleanupState(b, paid)), "null", "0", 1)),
	} {
		if s.save(bad, false) == nil {
			t.Fatalf("unsafe cleanup allowed: %s", bad)
		}
		checkFile(t, s.file, string(old))
	}
	for _, pair := range [][2]string{
		{"Project saved", "Lap corrected"},
		{"Project saved", "Lap deleted"},
		{"Project saved", "Lap added manually"},
		{"\"minutes\":0", "\"minutes\":1"},
		{"\"change\":0", "\"change\":1"},
		{"\"depositChange\":0", "\"depositChange\":1"},
		{"\"days\":[]", "\"days\":[{\"minutes\":0,\"ms\":5000}]"},
		{"\"days\":[]", "\"days\":null"},
		{"\"gross\":0", "\"gross\":1"},
	} {
		protected := strings.Replace(a, pair[0], pair[1], 1)
		if protected == a || validCleanup(cleanupState(protected), cleanupState()) {
			t.Fatal("protected save accepted", pair)
		}
	}
	check(t, os.WriteFile(s.folder, []byte("occupied"), 0600))
	if s.save(cleanupState(b, paid), false) == nil {
		t.Fatal("cleaned log without a backup")
	}
	checkFile(t, s.file, string(old))
	if s.current() != string(old) {
		t.Fatal("changed live data")
	}
	check(t, s.save(cleanupState(), true)) // explicit restore still available
}
