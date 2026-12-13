package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Lapdesk 3.0.2 and 2.9 hold the same exclusive app.lock while running.
// Never open the stable data as a writable store, even for migration.
func readOriginal(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "time.json"))
	if os.IsNotExist(err) {
		return "", errors.New("No Lapdesk 2.9 records found in this Windows account.")
	}
	if err != nil {
		return "", err
	}
	var state workState
	if !validState(data) || !checkFocus(data) || json.Unmarshal(data, &state) != nil || state.Version != 2 {
		return "", errors.New("This file cannot be imported. Open and save it in Lapdesk 2.9 first.")
	}
	if state.Open != nil {
		return "", errors.New("Close Lapdesk 3.0.2, stop the timer and save your project in 2.9 before importing.")
	}
	return string(data), nil
}
