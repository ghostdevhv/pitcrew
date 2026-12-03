// Package audit appends guard decisions to a JSON-lines log.
package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Entry is one audit record.
type Entry struct {
	TS      string `json:"ts"`
	Source  string `json:"source"`
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
	Command string `json:"command"`
}

// Write appends an entry. Failures are ignored: logging must never change a decision.
func Write(path, source, command string, allowed bool, reason string) {
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(Entry{time.Now().Format(time.RFC3339), source, allowed, reason, command})
	_, _ = f.Write(append(b, '\n'))
}
