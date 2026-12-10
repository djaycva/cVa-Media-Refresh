package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func useTempConfig(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.ini")
	t.Setenv("MEDIAREFRESH_CONFIG", p)
	return p
}

func TestSaveFileConfigRoundTrip(t *testing.T) {
	p := useTempConfig(t)
	in := FileConfig{Path: p, PlexURL: "192.168.1.9", PlexToken: "tok", TautulliURL: "192.168.1.9:8282",
		TautulliKey: "key", WaitMode: "fixed", WaitSeconds: 90}
	if err := saveFileConfig(in); err != nil {
		t.Fatal(err)
	}
	if got := loadFileConfig(); got != in {
		t.Errorf("round trip:\n got %+v\nwant %+v", got, in)
	}
	b, _ := os.ReadFile(p)
	// Setup reads these sections and keys back with ReadINIStr.
	for _, want := range []string{"[Plex]\r\nURL=192.168.1.9\r\nToken=tok", "[Tautulli]\r\nURL=192.168.1.9:8282\r\nAPIKey=key", "[Wait]\r\nMode=fixed\r\nSeconds=90"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("config.ini missing %q:\n%s", want, b)
		}
	}
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temporary file left behind")
	}
}

func TestParseArgsWait(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		fc    FileConfig
		fixed bool
		wait  int
	}{
		{"defaults", nil, FileConfig{}, false, defaultMaxWait},
		{"saved smart", nil, FileConfig{WaitMode: "smart", WaitSeconds: 600}, false, 600},
		{"saved fixed", nil, FileConfig{WaitMode: "fixed", WaitSeconds: 45}, true, 45},
		{"-fixed-wait ignores a smart number", []string{"-fixed-wait"}, FileConfig{WaitSeconds: 600}, true, defaultFixedWait},
		{"-wait wins", []string{"-wait", "30"}, FileConfig{WaitSeconds: 600}, false, 30},
		{"negative", []string{"-wait", "-5"}, FileConfig{}, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := parseArgs(c.args, c.fc)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.FixedWait != c.fixed || cfg.Wait != c.wait {
				t.Errorf("fixed=%v wait=%d, want fixed=%v wait=%d", cfg.FixedWait, cfg.Wait, c.fixed, c.wait)
			}
		})
	}
	cfg, _ := parseArgs([]string{"-background", "-libraries", "A, B"}, FileConfig{})
	if !cfg.Background || !cfg.LibsFromFlag || len(cfg.Libraries) != 2 {
		t.Errorf("unexpected %+v", cfg)
	}
	if !hasArg([]string{"--background"}, "background") || hasArg([]string{"-keepopen"}, "background") {
		t.Error("hasArg")
	}
}

func TestSettingsFormKeepsSecrets(t *testing.T) {
	p := useTempConfig(t)
	saveFileConfig(FileConfig{Path: p, PlexURL: "1.2.3.4", PlexToken: "saved-tok", TautulliURL: "1.2.3.4:8282", TautulliKey: "saved-key"})

	f := SettingsForm{PlexURL: " 5.6.7.8 ", TautulliURL: "5.6.7.8:8282", WaitMode: "smart", WaitSeconds: 600}
	fc, err := f.resolve(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if fc.PlexToken != "saved-tok" || fc.TautulliKey != "saved-key" || fc.PlexURL != "5.6.7.8" {
		t.Errorf("blank secrets should keep the saved ones: %+v", fc)
	}
	f.PlexToken, f.TautulliKey = "new-tok", "new-key"
	if fc, _ = f.resolve(Config{}); fc.PlexToken != "new-tok" || fc.TautulliKey != "new-key" {
		t.Errorf("typed secrets should replace the saved ones: %+v", fc)
	}

	c := applyFileConfig(Config{FromFlag: map[string]bool{"libraries": true, "wait": true}}, fc)
	if c.PlexURL != "http://5.6.7.8:32400" || c.TautulliURL != "http://5.6.7.8:8282" || c.Wait != 600 || c.FixedWait {
		t.Errorf("applyFileConfig: %+v", c)
	}
	if !c.FromFlag["libraries"] || c.FromFlag["wait"] {
		t.Errorf("only -libraries should still count as from the command line: %v", c.FromFlag)
	}

	for _, bad := range []SettingsForm{
		{TautulliURL: "x", WaitMode: "smart", WaitSeconds: 600},
		{PlexURL: "x", WaitMode: "smart", WaitSeconds: 600},
		{PlexURL: "x", TautulliURL: "y", WaitMode: "smart", WaitSeconds: 10},
		{PlexURL: "x", TautulliURL: "y", WaitMode: "fixed", WaitSeconds: -1},
		{PlexURL: "x\r\n[Plex]", TautulliURL: "y", WaitMode: "fixed", WaitSeconds: 5},
	} {
		if _, err := bad.resolve(Config{}); err == nil {
			t.Errorf("expected an error for %+v", bad)
		}
	}
}

func TestLogBook(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	lb := OpenLogBook([]string{filepath.Join(string([]byte{0}), "bad"), dir})
	if lb.Dir() != dir {
		t.Fatalf("Dir() = %q, want %q", lb.Dir(), dir)
	}
	now := time.Date(2026, 12, 10, 14, 5, 9, 0, time.Local)
	lb.Write(now, "ok", "Animation refreshed")
	lb.Write(now, "sep", "Run 2")
	b, err := os.ReadFile(filepath.Join(dir, "MediaRefresh-2026-12-10.log"))
	if err != nil {
		t.Fatal(err)
	}
	want := "2026-12-10 14:05:09  DONE   Animation refreshed\r\n2026-12-10 14:05:09  ----- Run 2 -----\r\n"
	if string(b) != want {
		t.Errorf("log file:\n%q\nwant\n%q", b, want)
	}

	for _, day := range []string{"2026-11-10", "2026-11-09", "2025-01-01"} {
		os.WriteFile(filepath.Join(dir, "MediaRefresh-"+day+".log"), []byte("x"), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "other.log"), []byte("x"), 0o644)
	lb.Prune(now)
	for name, keep := range map[string]bool{
		"MediaRefresh-2026-12-10.log": true,
		"MediaRefresh-2026-11-10.log": true, // exactly 30 days old
		"MediaRefresh-2026-11-09.log": false,
		"MediaRefresh-2025-01-01.log": false,
		"other.log":                   true,
	} {
		_, err := os.Stat(filepath.Join(dir, name))
		if exists := err == nil; exists != keep {
			t.Errorf("%s: exists=%v, want %v", name, exists, keep)
		}
	}

	var nobody *LogBook
	nobody.Write(now, "info", "no panic") // nowhere to write: ignored
	(&LogBook{}).Write(now, "info", "no panic")
}

func TestParseTaskCSV(t *testing.T) {
	got := parseTaskCSV("\r\n\"\\cVa Media Refresh\",\"11/12/2026 3:00:00 AM\",\"Ready\"\r\n")
	if got == nil || got.NextRun != "11/12/2026 3:00:00 AM" || got.Status != "Ready" {
		t.Errorf("parseTaskCSV = %+v", got)
	}
	reg := "\r\nHKEY_LOCAL_MACHINE\\Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\cVaMediaRefresh\r\n" +
		"    DisplayName    REG_SZ    cVa Media Refresh\r\n" +
		"    ScheduleOn    REG_SZ    1\r\n    ScheduleEvery    REG_SZ    Every hour\r\n    ScheduleTime    REG_SZ    03:00\r\n"
	if s := parseRegSchedule(reg); s != "Every hour from 03:00" {
		t.Errorf("parseRegSchedule = %q", s)
	}
	if s := parseRegSchedule(strings.Replace(reg, "Every hour", "Once a day", 1)); s != "Once a day at 03:00" {
		t.Errorf("parseRegSchedule daily = %q", s)
	}
	if s := parseRegSchedule(strings.Replace(reg, "ScheduleOn    REG_SZ    1", "ScheduleOn    REG_SZ    0", 1)); s != "" {
		t.Errorf("parseRegSchedule off = %q", s)
	}
	if parseTaskCSV("") != nil || parseTaskCSV("ERROR: not found") != nil {
		t.Error("want nil for no task")
	}
}
