package main

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// The installer writes the Plex and Tautulli details to
// C:\ProgramData\MediaRefresh\config.ini, which every Windows account can
// read (so Task Scheduler works under any user):
//
//	[Plex]
//	URL=http://192.168.1.9:32400
//	Token=...
//	[Tautulli]
//	URL=http://192.168.1.9:8282
//	APIKey=...
//
// Set MEDIAREFRESH_CONFIG to use another file (handy for testing).

type FileConfig struct {
	Path        string
	PlexURL     string
	PlexToken   string
	TautulliURL string
	TautulliKey string
}

func configPath() string {
	if p := os.Getenv("MEDIAREFRESH_CONFIG"); p != "" {
		return p
	}
	if pd := os.Getenv("ProgramData"); pd != "" {
		return filepath.Join(pd, "MediaRefresh", "config.ini")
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
		}
	}
	return fc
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
