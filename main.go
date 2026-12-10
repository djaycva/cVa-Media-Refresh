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
	defaultWaitSeconds = 120

	closeAfterOK       = 5  // seconds before closing when everything worked
	closeAfterProblems = 15 // longer, so there's time to read what went wrong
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
	Wait         int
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
	fs.IntVar(&c.Wait, "wait", defaultWaitSeconds, "Seconds to wait between the Plex and Tautulli refresh")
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
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "libraries" {
			c.LibsFromFlag = true
		}
	})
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
