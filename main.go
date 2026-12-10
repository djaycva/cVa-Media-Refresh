// MediaRefresh - refreshes all Plex libraries, waits, then asks Tautulli to
// refresh its media info for the selected libraries.
//
// GUI build: a local-only web UI shown in an Edge app window. The log is kept
// in memory only and disappears when the window is closed. The window closes
// by itself a few seconds after a refresh finishes.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

// version is set at build time with -ldflags "-X main.version=..."
var version = "dev"

// Defaults. Setup writes the real addresses and keys to config.ini (see
// config.go); command-line options override both.
const (
	defaultPlexURL     = "http://192.168.1.9:32400"
	defaultTautulliURL = "http://192.168.1.9:8282"
	defaultMaxWait     = 900 // smart wait: longest to wait for Plex to finish scanning
	defaultFixedWait   = 120 // -fixed-wait: the old plain countdown

	closeAfterOK       = 5  // seconds before closing when everything worked
	closeAfterProblems = 15 // longer, so there's time to read what went wrong
)

// Smart-wait timing; variables so tests can shorten them.
var (
	scanPollEvery = 3 * time.Second   // how often Plex is asked
	scanGrace     = 20 * time.Second  // how long to wait for a scan to show up
	fallbackWait  = 120 * time.Second // fixed wait used if Plex can't be asked
)

var defaultLibraries = []string{
	"Animation",
	"DC & Marvel",
	"English",
	"Foreign",
	"Tamil",
	"Dragon Ball",
	"TV Shows",
	"Animated Series",
}

type Config struct {
	PlexURL      string
	PlexToken    string
	TautulliURL  string
	TautulliKey  string
	Wait         int  // smart wait: the most to wait; fixed wait: how long to wait
	FixedWait    bool // plain countdown instead of watching the Plex scan
	Libraries    []string
	LibsFromFlag bool // -libraries given: use it instead of the saved selection
	AutoClose    bool
}

func parseFlags() (Config, error) {
	var c Config
	var libs string
	var keepOpen, legacyAutoClose, legacyNoPause bool
	fs := flag.NewFlagSet("MediaRefresh", flag.ContinueOnError)
	var usage bytes.Buffer
	fs.SetOutput(&usage)
	fc := loadFileConfig()
	fs.StringVar(&c.PlexURL, "plex-url", orDefault(fc.PlexURL, defaultPlexURL), "Plex server base URL")
	fs.StringVar(&c.PlexToken, "plex-token", fc.PlexToken, "Plex token")
	fs.StringVar(&c.TautulliURL, "tautulli-url", orDefault(fc.TautulliURL, defaultTautulliURL), "Tautulli base URL")
	fs.StringVar(&c.TautulliKey, "tautulli-key", fc.TautulliKey, "Tautulli API key")
	fs.IntVar(&c.Wait, "wait", defaultMaxWait, "Most seconds to wait for the Plex scan to finish (with -fixed-wait: seconds to wait; default 120)")
	fs.BoolVar(&c.FixedWait, "fixed-wait", false, "Wait a fixed time instead of watching the Plex scan")
	fs.StringVar(&libs, "libraries", "", "Comma-separated Tautulli library names for this run (overrides the saved selection)")
	fs.BoolVar(&keepOpen, "keepopen", false, "Don't close the window after the refresh finishes")
	fs.BoolVar(&legacyAutoClose, "autoclose", false, "No longer needed: closing after the refresh is now the default")
	fs.BoolVar(&legacyNoPause, "nopause", false, "No longer needed: closing after the refresh is now the default")
	if err := fs.Parse(os.Args[1:]); err != nil {
		fs.PrintDefaults()
		return c, fmt.Errorf("%v\n\n%s", err, usage.String())
	}
	c.AutoClose = !keepOpen
	c.PlexURL = normalizeBase(c.PlexURL, "32400")
	c.TautulliURL = normalizeBase(c.TautulliURL, "8181")
	waitGiven := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "libraries":
			c.LibsFromFlag = true
		case "wait":
			waitGiven = true
		}
	})
	if c.FixedWait && !waitGiven {
		c.Wait = defaultFixedWait
	}
	c.Libraries = splitLibs(libs)
	if c.Wait < 0 {
		c.Wait = 0
	}
	return c, nil
}

func splitLibs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func main() {
	cfg, err := parseFlags()
	if err != nil {
		fatal("cVa Media Refresh: invalid options", err.Error())
	}

	store := LoadStore()
	runner := NewRunner(cfg, nil, store)
	hub := NewHub(cfg, runner.libNames())
	runner.hub = hub
	closer := &AutoCloser{hub: hub}

	url, err := startServer(cfg, hub, runner, store, closer)
	if err != nil {
		fatal("cVa Media Refresh", "Could not start the app: "+err.Error())
	}

	closeUI, uiLaunched := openUI(url)
	start := time.Now()
	runner.Start()

	exit := func() {
		closeUI()
		os.Exit(hub.ExitCode())
	}

	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-runner.Done():
			// Nobody is watching (no browser, or it never connected): just finish.
			if !uiLaunched || (!hub.EverConnected() && time.Since(start) > 60*time.Second) {
				exit()
			}
			if cfg.AutoClose {
				secs := closeAfterOK
				if hub.Snapshot().Problems > 0 {
					secs = closeAfterProblems
				}
				closer.Start(secs)
			}
		case <-tick.C:
			if closer.Expired() {
				hub.Update(func(s *State) { s.Closing = true; s.CloseIn = 0 })
				time.Sleep(1200 * time.Millisecond)
				exit()
			}
			// Window closed: last viewer left and didn't come back (reloads reconnect quickly).
			if hub.EverConnected() && hub.IdleFor() > 3*time.Second {
				exit()
			}
			if !hub.EverConnected() && time.Since(start) > 60*time.Second && !runner.Running() {
				exit()
			}
		}
	}
}
