package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"
)

const (
	notesLimit  = 512 * 1024
	minuteLimit = 1440
	byteLimit   = 256 * 1024 * 1024
	stampLayout = "20060102T150405.000Z"
)

var deletionPattern = regexp.MustCompile(`^Before-(delete|cleanup)-[0-9]{8}T[0-9]{6}\.[0-9]{3}Z\.json$`)
var minutePattern = regexp.MustCompile(`^Lapdesk-[0-9]{8}T[0-9]{6}\.[0-9]{3}Z\.json$`)

type backupStatus struct {
	Timestamp int64  `json:"timestamp"`
	Issue     string `json:"issue"`
}

type storage struct {
	mu           sync.Mutex
	file, folder string
	data         []byte
	last         backupStatus
	notesOpen    bool
	monitor      idleMonitor
}

func validState(data []byte) bool {
	var s struct {
		Projects []string                 `json:"projects"`
		Profiles []struct{ Notes string } `json:"profiles"`
		Laps     []struct {
			P int
			S int64
			E *int64
		} `json:"laps"`
		Version int               `json:"version"`
		Log     []struct{ P int } `json:"log"`
	}
	if json.Unmarshal(data, &s) != nil || s.Projects == nil || s.Laps == nil || s.Version > 2 {
		return false
	}
	for _, profile := range s.Profiles {
		if len(profile.Notes) > notesLimit {
			return false
		}
	}
	for _, e := range s.Log {
		if e.P < 0 || e.P >= len(s.Projects) {
			return false
		}
	}
	for _, l := range s.Laps {
		if l.P < 0 || l.P >= len(s.Projects) || l.S <= 0 || l.S > 8640000000000000 || l.E != nil && (*l.E < l.S || *l.E > 8640000000000000) {
			return false
		}
	}
	return true
}
func openStorage(dir string) (*storage, error) {
	s := &storage{file: filepath.Join(dir, "time.json"), folder: filepath.Join(dir, "Backups")}
	data, err := os.ReadFile(s.file)
	if os.IsNotExist(err) {
		data = []byte(`{"projects":[],"laps":[],"multi":false,"version":2}`)
	} else if err != nil {
		return nil, err
	}
	if !validState(data) {
		return nil, fmt.Errorf("Cannot read %s. Your file was left unchanged. Check time.json.bak and the Backups folder for an earlier copy.", s.file)
	}
	var meta struct{ Version int }
	json.Unmarshal(data, &meta)
	if meta.Version < 2 {
		path := filepath.Join(dir, "Before-Lapdesk-2.json")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if err := atomic(path, data); err != nil {
				return nil, fmt.Errorf("Could not back up the original data: %w", err)
			}
		} else if err != nil {
			return nil, err
		}
	}
	s.data = data
	return s, nil
}
func (s *storage) current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.data)
}

// A project deletion or log cleanup must have a separate recovery copy.
// Only full restores use the alternate Before-restore path.
func (s *storage) beforeDelete(data []byte) error {
	type roster struct {
		Projects []string
		Log      []struct{}
		Open     *int
	}
	var before, after roster
	if json.Unmarshal(s.data, &before) != nil || json.Unmarshal(data, &after) != nil {
		return errors.New("Could not check the project list.")
	}
	if len(after.Projects) >= len(before.Projects) {
		if len(after.Log) >= len(before.Log) {
			return nil
		}
		if before.Open != nil || after.Open != nil || !validCleanup(s.data, data) {
			return errors.New("Only empty saves in one closed project can be removed.")
		}
		return s.recoveryCopy("Before-cleanup-")
	}
	if before.Open != nil || after.Open != nil || len(after.Projects)+1 != len(before.Projects) {
		return errors.New("Save the open project first and delete one project at a time.")
	}
	return s.recoveryCopy("Before-delete-")
}
func (s *storage) recoveryCopy(prefix string) error {
	if err := os.MkdirAll(s.folder, 0700); err != nil {
		return err
	}
	return s.writeRecovery(s.folder, prefix, time.Now().UTC())
}

// Preserve every recovery point, including restores in the same millisecond
// or after the system clock was changed. Caller holds s.mu.
func (s *storage) writeRecovery(dir, prefix string, when time.Time) error {
	for ; ; when = when.Add(time.Millisecond) {
		target := filepath.Join(dir, prefix+when.Format(stampLayout)+".json")
		if _, err := os.Lstat(target); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		return atomic(target, s.data)
	}
}
func (s *storage) save(data []byte, restoring bool) error {
	return s.saveChanges(data, restoring, -1)
}
func (s *storage) saveChanges(data []byte, restoring bool, clear int) error {
	_, err := s.saveFromView(data, restoring, clear)
	return err
}

// Caller holds s.mu for the full read, validation and atomic write.
func (s *storage) writeLocked(data []byte, restoring bool, clear int) error {
	if !validState(data) || !checkFocus(data) {
		return errors.New("Invalid timer data")
	}
	if restoring {
		var previous struct{ Open *int }
		if s.notesOpen || json.Unmarshal(s.data, &previous) != nil || previous.Open != nil {
			return errors.New("Close Notes and save the open project before restoring records.")
		}
		if err := s.writeRecovery(filepath.Dir(s.file), "Before-restore-", time.Now().UTC()); err != nil {
			return err
		}
	}
	if !restoring {
		if err := checkHistories(s.data, data, clear); err != nil {
			return err
		}
		if err := s.beforeDelete(data); err != nil {
			return fmt.Errorf("No changes saved. Could not complete the deletion check or backup: %w", err)
		}
	}
	if err := atomic(s.file+".bak", s.data); err != nil {
		return err
	}
	if err := atomic(s.file, data); err != nil {
		return err
	}
	s.data = data
	return nil
}

func (s *storage) copies() ([]string, error) {
	entries, err := os.ReadDir(s.folder)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		if entry.Type().IsRegular() && (minutePattern.MatchString(entry.Name()) || deletionPattern.MatchString(entry.Name())) {
			names = append(names, entry.Name())
		}
	}
	suffix := func(name string) string { return name[len(name)-len(stampLayout)-len(".json"):] }
	sort.SliceStable(names, func(i, j int) bool { return suffix(names[i]) > suffix(names[j]) })
	return names, nil
}

func (s *storage) loadCopy(name string) (string, error) {
	if !minutePattern.MatchString(name) && !deletionPattern.MatchString(name) {
		return "", errors.New("Select a Lapdesk backup.")
	}
	path := filepath.Join(s.folder, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("This backup is unavailable. Refresh the list.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !validState(data) {
		return "", errors.New("Cannot read that backup. Choose a different one.")
	}
	return string(data), nil
}

func (s *storage) status() backupStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// The native clock keeps working when the WebView is minimized or throttled.
// A snapshot contains exactly the last committed state, including open timers.
func (s *storage) backup(now time.Time) {
	s.mu.Lock()
	data := s.data
	s.mu.Unlock()
	path := filepath.Join(s.folder, "Lapdesk-"+now.UTC().Format(stampLayout)+".json")
	err := os.MkdirAll(s.folder, 0700)
	if err == nil {
		err = atomic(path, data)
	}
	written := err == nil
	if written {
		err = s.prune(path, minuteLimit, byteLimit)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if written {
		s.last.Timestamp = now.UnixMilli()
	}
	s.last.Issue = ""
	if err != nil {
		s.last.Issue = err.Error()
	}
}
func (s *storage) prune(keep string, n int, limit int64) error {
	names, err := s.copies()
	if err != nil {
		return err
	}
	info, err := os.Stat(keep)
	if err != nil {
		return err
	}
	used := info.Size()
	count := 1
	for _, name := range names {
		if !minutePattern.MatchString(name) {
			continue
		}
		path := filepath.Join(s.folder, name)
		if path == keep {
			continue
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		used += info.Size()
		count++
		if count > n || used > limit {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}
func (s *storage) schedule(period time.Duration) func() {
	stop, done := make(chan struct{}), make(chan struct{})
	ticker := time.NewTicker(period)
	s.backup(time.Now())
	go func() {
		defer close(done)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.backup(time.Now())
			case <-stop:
				return
			}
		}
	}()
	return func() { close(stop); <-done }
}

func atomic(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), "save-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	c := f.Close()
	if e != nil {
		return e
	}
	if c != nil {
		return c
	}
	return os.Rename(f.Name(), path)
}

// UI and native window both consult the durable open-project state.
type workState struct {
	Open     *int                      `json:"open"`
	Profiles []struct{ Archived bool } `json:"profiles"`
	Projects []string                  `json:"projects"`
	Laps     []struct {
		P     int
		E     *int64
		Draft bool
	} `json:"laps"`
	Version int  `json:"version"`
	Multi   bool `json:"multi"`
}

func checkFocus(data []byte) bool {
	var state workState
	if json.Unmarshal(data, &state) != nil {
		return false
	}
	if state.Version < 2 {
		return true
	} // The upgrade step handles old simultaneous timers.
	if state.Multi || state.Open != nil && (*state.Open < 0 || *state.Open >= len(state.Projects)) {
		return false
	}
	if state.Open != nil && *state.Open < len(state.Profiles) && state.Profiles[*state.Open].Archived {
		return false
	}
	running := 0
	for _, l := range state.Laps {
		if l.E == nil {
			running++
		}
		if (l.E == nil || l.Draft) && (state.Open == nil || l.P != *state.Open) {
			return false
		}
	}
	return running <= 1
}
func (s *storage) guardNotes(open bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notesOpen = open
}
func (s *storage) exitWarning() string {
	s.mu.Lock()
	editing := s.notesOpen
	s.mu.Unlock()
	if editing {
		return "Choose Save & close in Project notes before closing Lapdesk."
	}
	var v workState
	if json.Unmarshal([]byte(s.current()), &v) != nil || v.Open == nil {
		return ""
	}
	for _, l := range v.Laps {
		if l.E == nil {
			return "A lap is running. Press Stop, then Save project before closing Lapdesk."
		}
	}
	return "This project is still open. Press Save project before closing Lapdesk."
}
