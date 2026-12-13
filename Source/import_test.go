package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadOriginalIsolated(t *testing.T) {
	original, preview := t.TempDir(), t.TempDir()
	if _, err := readOriginal(original); err == nil {
		t.Fatal("missing file was accepted")
	}
	path := filepath.Join(original, "time.json")
	for _, s := range []string{"corrupt", `{"projects":[],"version":3,"laps":[]}`, `{"projects":["P"],"version":2,"open":0,"laps":[]}`, `{"projects":["P"],"version":2,"laps":[{"p":0,"s":1}]}`} {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readOriginal(original); err == nil {
			t.Fatal("imported malformed or active records")
		}
	}
	raw := `{"projects":["P"],"version":2,"laps":[],"profiles":[{"notes":"private"}]}`
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	copy, err := readOriginal(original)
	if err != nil || copy != raw {
		t.Fatal(err, copy)
	}
	s, err := openStorage(preview)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.save([]byte(copy), true); err != nil {
		t.Fatal(err)
	}
	planned := raw[:len(raw)-1] + `,"plan":{"goals":[],"income":[],"orders":{},"paid":{},"schedule":{}}}`
	if err = s.save([]byte(planned), false); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.backup(now)
	backed, err := s.loadCopy("Lapdesk-" + now.UTC().Format(stampLayout) + ".json")
	if err != nil || backed != planned {
		t.Fatal(err, backed)
	}
	reopened, err := openStorage(preview)
	if err != nil || reopened.current() != planned {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != raw {
		t.Fatal("source changed")
	}
	files, err := os.ReadDir(original)
	if err != nil || len(files) != 1 {
		t.Fatal("unexpected files in original")
	}
}
