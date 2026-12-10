package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Setup (and the app's Settings panel) keep the Plex and Tautulli details in
// C:\ProgramData\MediaRefresh\config.ini. Setup lets every Windows account
// change that folder, so the app, the Settings panel and the background task
// (which runs as SYSTEM) all share one copy:
//
//	[Plex]
//	URL=http://192.168.1.9:32400
//	Token=...
//	[Tautulli]
//	URL=http://192.168.1.9:8282
//	APIKey=...
//	[Wait]
//	Mode=smart        ; or fixed
//	Seconds=900       ; smart: the most to wait; fixed: how long to wait
//
// Set MEDIAREFRESH_CONFIG to use another file (handy for testing); library
// choices and logs then live next to it too.

type FileConfig struct {
	Path        string
	PlexURL     string
	PlexToken   string
	TautulliURL string
	TautulliKey string
	WaitMode    string // "smart" (default) or "fixed"
	WaitSeconds int    // 0 = the default for the mode
}

func configPath() string {
	if p := os.Getenv("MEDIAREFRESH_CONFIG"); p != "" {
		return p
	}
	if pd := os.Getenv("ProgramData"); pd != "" {
		return filepath.Join(pd, "MediaRefresh", "config.ini")
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "MediaRefresh", "config.ini")
	}
	return ""
}

// dataDir is where config.ini, library choices and logs are kept.
func dataDir() string {
	if p := configPath(); p != "" {
		return filepath.Dir(p)
	}
	return ""
}

// loadFileConfig reads the config file; a missing file just gives empty values.
func loadFileConfig() FileConfig {
	fc := FileConfig{Path: configPath()}
	if fc.Path == "" {
		return fc
	}
	f, err := os.Open(fc.Path)
	if err != nil {
		return fc
	}
	defer f.Close()

	section := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch section + "." + k {
		case "plex.url":
			fc.PlexURL = v
		case "plex.token":
			fc.PlexToken = v
		case "tautulli.url":
			fc.TautulliURL = v
		case "tautulli.apikey":
			fc.TautulliKey = v
		case "wait.mode":
			fc.WaitMode = strings.ToLower(v)
		case "wait.seconds":
			fc.WaitSeconds, _ = strconv.Atoi(v)
		}
	}
	return fc
}

// saveFileConfig writes config.ini in the layout setup uses (setup reads it
// back to prefill its page). It writes a temporary file first so a failed
// save never leaves a half-written config.
func saveFileConfig(fc FileConfig) error {
	if fc.Path == "" {
		return fmt.Errorf("no place to save settings")
	}
	mode := fc.WaitMode
	if mode != "fixed" {
		mode = "smart"
	}
	var b strings.Builder
	b.WriteString("; cVa Media Refresh settings. Written by setup and by the app's Settings panel.\r\n")
	fmt.Fprintf(&b, "[Plex]\r\nURL=%s\r\nToken=%s\r\n\r\n", fc.PlexURL, fc.PlexToken)
	fmt.Fprintf(&b, "[Tautulli]\r\nURL=%s\r\nAPIKey=%s\r\n\r\n", fc.TautulliURL, fc.TautulliKey)
	fmt.Fprintf(&b, "[Wait]\r\nMode=%s\r\n", mode)
	if fc.WaitSeconds > 0 {
		fmt.Fprintf(&b, "Seconds=%d\r\n", fc.WaitSeconds)
	}
	if err := os.MkdirAll(filepath.Dir(fc.Path), 0o755); err != nil {
		return err
	}
	tmp := fc.Path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, fc.Path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func orDefault(v, def string) string {
	if v != "" {
		return v
	}
	return def
}

// normalizeBase turns what someone typed into a base URL:
//
//	192.168.1.9          -> http://192.168.1.9:<defPort>
//	192.168.1.9:8282     -> http://192.168.1.9:8282
//	http://host:8282/home   unchanged (a full URL is used as typed)
//
// The default port is only added when no scheme was typed, so reverse-proxy
// URLs like https://plex.example.com keep working.
func normalizeBase(raw, defPort string) string {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	if s == "" || strings.Contains(s, "://") {
		return s
	}
	host, rest := s, ""
	if i := strings.Index(s, "/"); i >= 0 {
		host, rest = s[:i], s[i:]
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(strings.Trim(host, "[]"), defPort)
	}
	return "http://" + host + rest
}
