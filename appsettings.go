package main

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// The Settings panel: shows and saves what setup asked for (Plex and Tautulli
// addresses, token, API key) plus the wait. Secrets are never sent to the
// window: it only learns whether one is saved, and a blank box keeps it.

const scheduledTaskName = "cVa Media Refresh"

type TaskInfo struct {
	NextRun  string `json:"nextRun,omitempty"`
	Status   string `json:"status,omitempty"`
	Schedule string `json:"schedule,omitempty"` // e.g. "Every hour from 03:00"
}

// parseTaskCSV reads `schtasks /Query /FO CSV /NH` output:
// "\cVa Media Refresh","11/12/2026 3:00:00 AM","Ready"
func parseTaskCSV(out string) *TaskInfo {
	recs, err := csv.NewReader(strings.NewReader(strings.TrimSpace(out))).ReadAll()
	if err != nil || len(recs) == 0 || len(recs[0]) < 3 {
		return nil
	}
	return &TaskInfo{NextRun: recs[0][1], Status: recs[0][2]}
}

// parseRegSchedule reads the schedule setup saved, from `reg query` output:
//
//	ScheduleOn    REG_SZ    1
//	ScheduleEvery    REG_SZ    Every hour
//	ScheduleTime    REG_SZ    03:00
//
// It returns "" when no schedule was set up.
func parseRegSchedule(out string) string {
	v := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		name, rest, ok := strings.Cut(strings.TrimSpace(line), "REG_SZ")
		if ok {
			v[strings.TrimSpace(name)] = strings.TrimSpace(rest)
		}
	}
	if v["ScheduleOn"] != "1" {
		return ""
	}
	every := v["ScheduleEvery"]
	if every == "" {
		every = "Once a day"
	}
	if v["ScheduleTime"] == "" {
		return every
	}
	if every == "Once a day" {
		return "Once a day at " + v["ScheduleTime"]
	}
	return every + " from " + v["ScheduleTime"]
}

type SettingsView struct {
	PlexURL      string    `json:"plexUrl"`
	HasToken     bool      `json:"hasPlexToken"`
	TautulliURL  string    `json:"tautulliUrl"`
	HasKey       bool      `json:"hasTautulliKey"`
	WaitMode     string    `json:"waitMode"`
	WaitSeconds  int       `json:"waitSeconds"`
	ConfigPath   string    `json:"configPath"`
	LogDir       string    `json:"logDir"`
	LogDays      int       `json:"logDays"`
	Task         *TaskInfo `json:"task"`
	FromCmdLine  []string  `json:"fromCmdLine"`
	DefaultSmart int       `json:"defaultSmart"`
	DefaultFixed int       `json:"defaultFixed"`
}

// SettingsForm is what the window sends to save or test.
// A blank token or key means "keep the saved one".
type SettingsForm struct {
	PlexURL     string `json:"plexUrl"`
	PlexToken   string `json:"plexToken"`
	TautulliURL string `json:"tautulliUrl"`
	TautulliKey string `json:"tautulliKey"`
	WaitMode    string `json:"waitMode"`
	WaitSeconds int    `json:"waitSeconds"`
}

func settingsView(cfg Config, book *LogBook) SettingsView {
	fc := loadFileConfig()
	v := SettingsView{
		PlexURL:      orDefault(fc.PlexURL, displayURL(cfg.PlexURL)),
		HasToken:     fc.PlexToken != "" || cfg.PlexToken != "",
		TautulliURL:  orDefault(fc.TautulliURL, displayURL(cfg.TautulliURL)),
		HasKey:       fc.TautulliKey != "" || cfg.TautulliKey != "",
		WaitMode:     waitModeOf(cfg),
		WaitSeconds:  cfg.Wait,
		ConfigPath:   fc.Path,
		LogDir:       book.Dir(),
		LogDays:      logKeepDays,
		Task:         scheduledTask(),
		DefaultSmart: defaultMaxWait,
		DefaultFixed: defaultFixedWait,
	}
	for _, k := range []string{"plex-url", "plex-token", "tautulli-url", "tautulli-key", "wait", "fixed-wait"} {
		if cfg.FromFlag[k] {
			v.FromCmdLine = append(v.FromCmdLine, "-"+k)
		}
	}
	return v
}

// displayURL shows a URL the way setup asks for it: just IP:port for plain http.
func displayURL(u string) string {
	if rest, ok := strings.CutPrefix(u, "http://"); ok && !strings.Contains(rest, "/") {
		return rest
	}
	return u
}

// resolve turns the form into a FileConfig, filling a blank token or key
// from what's saved (or what this window is using).
func (f SettingsForm) resolve(cur Config) (FileConfig, error) {
	fc := loadFileConfig()
	out := FileConfig{
		Path:        fc.Path,
		PlexURL:     strings.TrimSpace(f.PlexURL),
		PlexToken:   strings.TrimSpace(f.PlexToken),
		TautulliURL: strings.TrimSpace(f.TautulliURL),
		TautulliKey: strings.TrimSpace(f.TautulliKey),
		WaitMode:    f.WaitMode,
		WaitSeconds: f.WaitSeconds,
	}
	if out.PlexToken == "" {
		out.PlexToken = orDefault(fc.PlexToken, cur.PlexToken)
	}
	if out.TautulliKey == "" {
		out.TautulliKey = orDefault(fc.TautulliKey, cur.TautulliKey)
	}
	if out.WaitMode != "fixed" {
		out.WaitMode = "smart"
	}
	switch {
	case out.PlexURL == "":
		return out, fmt.Errorf("Enter the Plex server address, for example 192.168.1.9")
	case out.TautulliURL == "":
		return out, fmt.Errorf("Enter the Tautulli address, for example 192.168.1.9:8282")
	case strings.ContainsAny(out.PlexURL+out.TautulliURL+out.PlexToken+out.TautulliKey, "\r\n"):
		return out, fmt.Errorf("Addresses and keys can't contain line breaks")
	case out.WaitMode == "smart" && (out.WaitSeconds < 60 || out.WaitSeconds > 4*3600):
		return out, fmt.Errorf("The longest wait must be between 1 and 240 minutes")
	case out.WaitMode == "fixed" && (out.WaitSeconds < 0 || out.WaitSeconds > 4*3600):
		return out, fmt.Errorf("The wait must be between 0 and 14400 seconds")
	}
	return out, nil
}

// applyFileConfig makes saved settings the ones this window uses.
// Library options from the command line stay as they were.
func applyFileConfig(cur Config, fc FileConfig) Config {
	c := cur
	c.PlexURL = normalizeBase(fc.PlexURL, "32400")
	c.PlexToken = fc.PlexToken
	c.TautulliURL = normalizeBase(fc.TautulliURL, "8181")
	c.TautulliKey = fc.TautulliKey
	c.FixedWait = fc.WaitMode == "fixed"
	c.Wait = defaultWait(c.FixedWait, fc)
	c.FromFlag = map[string]bool{"libraries": cur.FromFlag["libraries"]}
	return c
}

type TestResult struct {
	OK  bool   `json:"ok"`
	Msg string `json:"msg"`
}

// testConnections checks both servers with the given details.
func testConnections(c Config) (plex, taut TestResult) {
	client := &http.Client{Timeout: 10 * time.Second}
	done := make(chan struct{})
	go func() {
		defer close(done)
		titles, _, err := plexSections(client, c.PlexURL, c.PlexToken)
		if err != nil {
			plex = TestResult{false, shortErr(err)}
			return
		}
		plex = TestResult{true, fmt.Sprintf("Connected: %s", libCount(len(titles)))}
	}()
	libs, err := fetchLibraries(client, c)
	if err != nil {
		taut = TestResult{false, shortErr(err)}
	} else {
		taut = TestResult{true, fmt.Sprintf("Connected: %s", libCount(len(libs)))}
	}
	<-done
	return plex, taut
}
