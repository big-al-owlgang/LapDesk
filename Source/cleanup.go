package main

import (
	"encoding/json"
	"reflect"
)

// The storage layer independently checks any shrinking log. Work dates,
// laps, notes, totals, other projects and the order of retained rows must
// survive intact. Compare decoded JSON so reordered keys and escaping do
// not affect the check. All ledger amounts and times are safe integers.
func validCleanup(old, next []byte) bool {
	var a, b map[string]any
	if json.Unmarshal(old, &a) != nil || json.Unmarshal(next, &b) != nil {
		return false
	}
	rows, ok := a["log"].([]any)
	kept, ok2 := b["log"].([]any)
	if !ok || !ok2 || len(kept) >= len(rows) {
		return false
	}
	delete(a, "log")
	delete(b, "log")
	if !reflect.DeepEqual(a, b) {
		return false
	}
	previous := map[float64]map[string]any{}
	j, project := 0, float64(-1)
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return false
		}
		p, ok := row["p"].(float64)
		if !ok {
			return false
		}
		if j < len(kept) && reflect.DeepEqual(raw, kept[j]) {
			j++
		} else {
			if (project != -1 && project != p) || !unchangedSave(row, previous[p]) {
				return false
			}
			project = p
		}
		previous[p] = row
	}
	return j == len(kept)
}

func unchangedSave(row, previous map[string]any) bool {
	days, ok := row["days"].([]any)
	if row["reason"] != "Project saved" || !ok || len(days) != 0 {
		return false
	}
	for _, key := range []string{"change", "taxChange", "otherChange", "depositChange"} {
		if row[key] != float64(0) {
			return false
		}
	}
	for _, key := range []string{"minutes", "gross", "tax", "other", "deposit"} {
		v, ok := row[key].(float64)
		if !ok || (previous == nil && v != 0) || (previous != nil && v != previous[key]) {
			return false
		}
	}
	return true
}
