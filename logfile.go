package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Every log line is also appended to a file per day in the logs folder
// (C:\ProgramData\MediaRefresh\logs), so scheduled runs nobody watched can be
// checked later. Files older than logKeepDays are deleted when the app starts.
// Each line is opened, appended and closed, so the window and a background
// run can write to the same file at the same time.

const (
	logKeepDays  = 30
	logPrefix    = "MediaRefresh-"
	logDateFmt   = "2006-01-02"
	logLineStamp = "2006-01-02 15:04:05"
)

type LogBook struct {
	mu  sync.Mutex
	dir string
}

// logDirs lists where logs may go: next to config.ini, else the user's own
// app data folder (if the shared folder isn't writable).
func logDirs() []string {
	var out []string
	if d := dataDir(); d != "" {
		out = append(out, filepath.Join(d, "logs"))
	}
	if d, err := os.UserCacheDir(); err == nil { // %LOCALAPPDATA%
		out = append(out, filepath.Join(d, "MediaRefresh", "logs"))
	}
	return out
}

// OpenLogBook picks the first writable log folder and deletes old logs.
// It never fails: with nowhere to write, lines are simply not kept.
func OpenLogBook(dirs []string) *LogBook {
	for _, d := range dirs {
		if os.MkdirAll(d, 0o755) != nil {
			continue
		}
		probe := filepath.Join(d, ".write-test")
		if os.WriteFile(probe, nil, 0o644) != nil {
			continue
		}
		os.Remove(probe)
		lb := &LogBook{dir: d}
		lb.Prune(time.Now())
		return lb
	}
	return &LogBook{}
}

func (l *LogBook) Dir() string {
	if l == nil {
		return ""
	}
	return l.dir
}

func logFileName(t time.Time) string { return logPrefix + t.Format(logDateFmt) + ".log" }

// Write appends one line to today's file.
func (l *LogBook) Write(t time.Time, level, msg string) {
	if l == nil || l.dir == "" {
		return
	}
	var line string
	if level == "sep" {
		line = fmt.Sprintf("%s  ----- %s -----\r\n", t.Format(logLineStamp), msg)
	} else {
		line = fmt.Sprintf("%s  %-5s  %s\r\n", t.Format(logLineStamp), logLevelName(level), msg)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(l.dir, logFileName(t)), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	f.WriteString(line)
	f.Close()
}

func logLevelName(level string) string {
	switch level {
	case "ok":
		return "DONE"
	case "info", "warn", "error":
		return strings.ToUpper(level)
	}
	return strings.ToUpper(level)
}

// Prune deletes daily logs more than logKeepDays old (going by the date in
// the file name, which doesn't change when a file is copied).
func (l *LogBook) Prune(now time.Time) {
	if l == nil || l.dir == "" {
		return
	}
	cutoff := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -logKeepDays)
	matches, _ := filepath.Glob(filepath.Join(l.dir, logPrefix+"*.log"))
	for _, m := range matches {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(m), logPrefix), ".log")
		day, err := time.ParseInLocation(logDateFmt, name, time.Local)
		if err == nil && day.Before(cutoff) {
			os.Remove(m)
		}
	}
}
