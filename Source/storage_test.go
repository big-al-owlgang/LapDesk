package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const first = `{"projects":["Writing"],"laps":[{"p":0,"s":1234}],"multi":false}`
const second = `{"projects":["Writing"],"laps":[{"p":0,"s":1234,"e":3599123}],"multi":false,"version":2}`

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func checkFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	check(t, err)
	if string(data) != want {
		t.Fatalf("File mismatch for %s", path)
	}
}
func setup(t *testing.T) *storage {
	t.Helper()
	d := t.TempDir()
	check(t, os.WriteFile(filepath.Join(d, "time.json"), []byte(first), 0600))
	s, err := openStorage(d)
	check(t, err)
	return s
}
func TestUpgradeAndRestore(t *testing.T) {
	s := setup(t)
	d := filepath.Dir(s.file)
	now := time.Now()
	s.backup(now)
	check(t, s.save([]byte(second), false))
	s.backup(now.Add(time.Minute))
	paths, err := s.copies()
	check(t, err)
	if len(paths) != 2 {
		t.Fatal(paths)
	}
	a, err := s.loadCopy(paths[1])
	check(t, err)
	b, err := s.loadCopy(paths[0])
	check(t, err)
	if a != first || b != second || s.current() != second {
		t.Fatal("History changed")
	}
	checkFile(t, s.file+".bak", first)
	check(t, s.save([]byte(a), true))
	f, err := filepath.Glob(filepath.Join(d, "Before-restore-*.json"))
	check(t, err)
	if len(f) != 1 {
		t.Fatal(f)
	}
	checkFile(t, f[0], second)
	checkFile(t, filepath.Join(d, "Before-Lapdesk-2.json"), first)
	checkFile(t, s.file, first)
	if err := s.save([]byte("{"), false); err == nil {
		t.Fatal("accepted malformed data")
	}
	if _, err := s.loadCopy("../time.json"); err == nil {
		t.Fatal("accepted external file")
	}
	checkFile(t, s.file, first)
	check(t, os.WriteFile(s.file, []byte("invalid"), 0600))
	if _, err := openStorage(d); err == nil {
		t.Fatal("opened invalid file")
	}
	checkFile(t, s.file, "invalid")
}
func TestRetention(t *testing.T) {
	s := setup(t)
	now := time.Now()
	for i := 0; i < 6; i++ {
		s.backup(now.Add(time.Duration(i) * time.Minute))
	}
	unrelated := filepath.Join(s.folder, "keep-me.json")
	check(t, os.WriteFile(unrelated, []byte("test"), 0600))
	names, err := s.copies()
	check(t, err)
	latest := filepath.Join(s.folder, names[0])
	check(t, s.prune(latest, 3, byteLimit))
	x, err := s.copies()
	check(t, err)
	if len(x) != 3 || x[2] != names[2] {
		t.Fatal(x)
	}
	check(t, s.prune(latest, 3, 1))
	y, err := s.copies()
	check(t, err)
	if len(y) != 1 || y[0] != names[0] {
		t.Fatal(y)
	}
	checkFile(t, unrelated, "test")
}
func TestBackground(t *testing.T) {
	s := setup(t)
	period := time.Millisecond * 25
	if os.Getenv("REAL_MINUTE") != "" {
		period = time.Minute
	}
	stop := s.schedule(period)
	defer stop()
	initial := s.status().Timestamp
	check(t, s.save([]byte(second), false))
	end := time.Now().Add(period + 4*time.Second)
	for s.status().Timestamp == initial && time.Now().Before(end) {
		time.Sleep(time.Millisecond * 10)
	}
	names, err := s.copies()
	check(t, err)
	if len(names) < 2 {
		t.Fatal("No second snapshot", s.status())
	}
	checkFile(t, filepath.Join(s.folder, names[0]), second)
	if elapsed := s.status().Timestamp - initial; elapsed < period.Milliseconds()-5 {
		t.Fatal(elapsed)
	} else {
		t.Logf("New backup after %d ms", elapsed)
	}
}
func TestParallel(t *testing.T) {
	s := setup(t)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func(i int) { defer wg.Done(); s.backup(time.Now().Add(time.Duration(i) * time.Minute)) }(i)
		go func(i int) {
			defer wg.Done()
			data := fmt.Sprintf(`{"projects":["%d"],"laps":[]}`, i)
			if err := s.save([]byte(data), false); err != nil {
				t.Error(err)
			}
			_ = s.current()
			_ = s.status()
		}(i)
	}
	wg.Wait()
	checkFile(t, s.file, s.current())
	names, err := s.copies()
	check(t, err)
	for _, n := range names {
		_, err := s.loadCopy(n)
		check(t, err)
	}
}
func TestBackupFailure(t *testing.T) {
	s := setup(t)
	check(t, os.WriteFile(s.folder, []byte("occupied"), 0600))
	s.backup(time.Now())
	if s.status().Issue == "" {
		t.Fatal("Silent backup failure")
	}
	check(t, s.save([]byte(second), false))
	checkFile(t, s.file, second)
}
func TestProjectGuard(t *testing.T) {
	s := setup(t)
	for _, v := range []struct {
		open, laps, expect string
		disallowed         bool
	}{
		{"null", "[]", "", false},
		{"0", "[]", "This project", false},
		{"0", `[{"p":0,"s":123}]`, "A lap", false},
		{"0", `[{"p":0,"s":123,"e":456,"draft":true}]`, "This project", false},
		{"0", `[{"p":0,"s":123},{"p":0,"s":125}]`, "", true},
		{"1", `[{"p":0,"s":123}]`, "", true},
		{"null", `[{"p":0,"s":123,"e":456,"draft":true}]`, "", true},
		{"null", `[{"p":0,"s":123,"e":456}]`, "", false},
	} {
		d := fmt.Sprintf(`{"projects":["A","B"],"laps":%s,"open":%s,"version":2}`, v.laps, v.open)
		err := s.save([]byte(d), false)
		if (err != nil) != v.disallowed {
			t.Fatalf("Open state error in %s: %v", d, err)
		}
		if v.disallowed {
			continue
		}
		text := s.exitWarning()
		if v.expect == "" && text != "" || len(text) < len(v.expect) || text[:len(v.expect)] != v.expect {
			t.Fatalf("Wrong close response for %s: %s", d, text)
		}
	}
}

func TestDeleteProtectedBackup(t *testing.T) {
	d := t.TempDir()
	old := `{"projects":["A","B"],"profiles":[{},{"archived":true}],"laps":[{"p":0,"s":1,"e":2},{"p":1,"s":3,"e":4}],"log":[{"p":0},{"p":1}],"version":2}`
	after := `{"projects":["B"],"profiles":[{"archived":true}],"laps":[{"p":0,"s":3,"e":4}],"log":[{"p":0}],"version":2}`
	check(t, os.WriteFile(filepath.Join(d, "time.json"), []byte(old), 0600))
	s, err := openStorage(d)
	check(t, err)
	s.backup(time.Now().Add(-time.Minute))
	check(t, s.save([]byte(after), false))
	checkFile(t, s.file, after)
	names, err := s.copies()
	check(t, err)
	if len(names) != 2 || !deletionPattern.MatchString(names[0]) {
		t.Fatal(names)
	}
	copyName := names[0]
	s.backup(time.Now().Add(time.Minute))
	names, err = s.copies()
	check(t, err)
	check(t, s.prune(filepath.Join(s.folder, names[0]), 1, byteLimit))
	names, err = s.copies()
	check(t, err)
	if len(names) != 2 || names[1] != copyName {
		t.Fatal(names)
	}
	restored, err := s.loadCopy(copyName)
	check(t, err)
	if restored != old {
		t.Fatal("Incomplete pre-deletion snapshot")
	}
	check(t, s.save([]byte(restored), true))
	checkFile(t, s.file, old)
	if checkFocus([]byte(`{"version":2,"projects":["A"],"profiles":[{"archived":true}],"open":0,"laps":[]}`)) {
		t.Fatal("Opened archived project")
	}
	if validState([]byte(`{"version":2,"projects":["A"],"log":[{"p":1}],"laps":[]}`)) {
		t.Fatal("Accepted invalid log index")
	}
}
func TestDeletionFailsClosed(t *testing.T) {
	s := setup(t)
	check(t, s.save([]byte(second), false))
	check(t, os.WriteFile(s.folder, []byte("occupied"), 0600))
	empty := []byte(`{"projects":[],"laps":[],"version":2}`)
	if s.save(empty, false) == nil {
		t.Fatal("Deleted without recovery copy")
	}
	checkFile(t, s.file, second)
	if s.current() != second {
		t.Fatal("Changed memory after failed save")
	}
	// Restoring a snapshot with fewer projects keeps its separate recovery path.
	check(t, s.save(empty, true))
	checkFile(t, s.file, string(empty))
}

func TestLargeNotesAndRecovery(t *testing.T) {
	d := t.TempDir()
	s, err := openStorage(d)
	check(t, err)
	mk := func(note string) []byte {
		profile := map[string]string{"notes": note}
		data, err := json.Marshal(map[string]any{"version": 2, "projects": []string{"English", "Math"}, "profiles": []any{profile, profile}, "laps": []any{}})
		check(t, err)
		return data
	}
	// One emoji is four bytes in UTF-8, and JSON escape sequences do not
	// count against the editor's plaintext quota.
	text := strings.Repeat("🌿", notesLimit/4-1) + "<\n&>"
	if len(text) != notesLimit {
		t.Fatal(len(text))
	}
	data := mk(text)
	check(t, s.save(data, false))
	checkFile(t, s.file, string(data))
	s.backup(time.Now())
	names, err := s.copies()
	check(t, err)
	copy, err := s.loadCopy(names[0])
	check(t, err)
	if copy != string(data) {
		t.Fatal("Missing snapshot notes")
	}
	if err := s.save(mk(text+"x"), false); err == nil {
		t.Fatal("Exceeded per-project UTF-8 limit")
	}
	checkFile(t, s.file, string(data))
	reopened, err := openStorage(d)
	check(t, err)
	if reopened.current() != string(data) {
		t.Fatal("Lost notes on reopening")
	}
	reopened.guardNotes(true)
	if reopened.exitWarning() == "" {
		t.Fatal("Open notes must block exit")
	}
	reopened.guardNotes(false)
	if reopened.exitWarning() != "" {
		t.Fatal("Close guard left in place after closing editor")
	}
	check(t, s.save(mk(""), false))
	check(t, s.save([]byte(copy), true))
	checkFile(t, s.file, string(data))
}

func TestRestoreGuardAndRecoveryNames(t *testing.T) {
	s := setup(t)
	check(t, s.save([]byte(second), false))
	s.guardNotes(true)
	if s.save([]byte(first), true) == nil {
		t.Fatal("restore allowed while editing notes")
	}
	checkFile(t, s.file, second)
	s.guardNotes(false)
	now := time.Now().UTC()
	dir := filepath.Dir(s.file)
	file := func(at time.Time) string { return filepath.Join(dir, "Before-restore-"+at.Format(stampLayout)+".json") }
	check(t, os.WriteFile(file(now), []byte(first), 0600))
	s.mu.Lock()
	err := s.writeRecovery(dir, "Before-restore-", now)
	s.mu.Unlock()
	check(t, err)
	checkFile(t, file(now), first)
	checkFile(t, file(now.Add(time.Millisecond)), second)
}
