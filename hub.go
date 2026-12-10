package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

type Step struct {
	Status string `json:"status"` // pending, running, ok, error, skipped
	Detail string `json:"detail"`
}

type LibState struct {
	Name   string `json:"name"`
	Type   string `json:"type,omitempty"` // movie, show, artist, photo (when known)
	Status string `json:"status"`         // pending, running, ok, error, missing, skipped
	ID     string `json:"id,omitempty"`
	Secs   int    `json:"secs"`
	Err    string `json:"err,omitempty"`
}

type State struct {
	Phase       string     `json:"phase"` // idle, plex, wait, tautulli, done
	Running     bool       `json:"running"`
	Run         int        `json:"run"`
	Plex        Step       `json:"plex"`
	WaitTotal   int        `json:"waitTotal"`
	WaitLeft    int        `json:"waitLeft"`
	WaitStatus  string     `json:"waitStatus"`  // pending, running, ok, skipped, timeout
	WaitMode    string     `json:"waitMode"`    // smart (watch the Plex scan) or fixed (countdown)
	WaitElapsed int        `json:"waitElapsed"` // smart: seconds waited so far
	WaitDetail  string     `json:"waitDetail"`  // smart: what Plex is doing
	Tautulli    Step       `json:"tautulli"`
	Libs        []LibState `json:"libs"`
	Problems    int        `json:"problems"`
	CloseIn     int        `json:"closeIn"` // seconds until the window closes (0 = not counting down)
	Closing     bool       `json:"closing"`
}

type LogLine struct {
	TS    string `json:"ts"`
	Level string `json:"level"` // info, ok, warn, error, sep
	Msg   string `json:"msg"`
}

type ConfigView struct {
	Plex         string `json:"plex"`
	Tautulli     string `json:"tautulli"`
	AutoClose    bool   `json:"autoClose"`
	LibsFromFlag bool   `json:"libsFromFlag"`
	Version      string `json:"version"`
	LogDir       string `json:"logDir"`  // where log files go ("" = not kept)
	LogDays      int    `json:"logDays"` // how long log files are kept
}

// Hub holds the current state and the log, and fans updates out to connected
// windows. Log lines also go to the daily log file (see logfile.go).
type Hub struct {
	mu            sync.Mutex
	cfg           ConfigView
	state         State
	logs          []LogLine
	book          *LogBook
	clients       map[chan []byte]struct{}
	everConnected bool
	lastLeft      time.Time
}

func configView(c Config, book *LogBook) ConfigView {
	return ConfigView{Plex: hostOf(c.PlexURL), Tautulli: hostOf(c.TautulliURL),
		AutoClose: c.AutoClose, LibsFromFlag: c.LibsFromFlag, Version: version,
		LogDir: book.Dir(), LogDays: logKeepDays}
}

func NewHub(c Config, libs []string, book *LogBook) *Hub {
	h := &Hub{
		cfg:     configView(c, book),
		book:    book,
		clients: map[chan []byte]struct{}{},
	}
	h.state = State{Phase: "idle", WaitTotal: c.Wait, WaitLeft: c.Wait, WaitStatus: "pending", WaitMode: waitModeOf(c),
		Plex: Step{Status: "pending"}, Tautulli: Step{Status: "pending", Detail: libCount(len(libs))},
		Libs: pendingLibs(libs)}
	return h
}

func waitModeOf(c Config) string {
	if c.FixedWait {
		return "fixed"
	}
	return "smart"
}

func (h *Hub) broadcastLocked(v any) {
	b, _ := json.Marshal(v)
	for ch := range h.clients {
		select {
		case ch <- b:
		default: // slow client; it will resync on reconnect
		}
	}
}

func (h *Hub) Update(fn func(*State)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(&h.state)
	h.broadcastLocked(map[string]any{"t": "state", "state": h.state})
}

func (h *Hub) Snapshot() State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}

// SetConfig shows new server details after Settings are saved.
func (h *Hub) SetConfig(c Config) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cfg = configView(c, h.book)
	if !h.state.Running {
		h.state.WaitMode, h.state.WaitTotal, h.state.WaitLeft = waitModeOf(c), c.Wait, c.Wait
		h.broadcastLocked(map[string]any{"t": "state", "state": h.state})
	}
	h.broadcastLocked(map[string]any{"t": "config", "config": h.cfg})
}

func (h *Hub) Log(level, format string, args ...any) {
	now := time.Now()
	line := LogLine{TS: now.Format("15:04:05"), Level: level, Msg: fmt.Sprintf(format, args...)}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.book.Write(now, level, line.Msg)
	h.logs = append(h.logs, line)
	h.broadcastLocked(map[string]any{"t": "log", "line": line})
}

// Subscribe registers a window and returns its channel plus the full initial snapshot.
func (h *Hub) Subscribe() (chan []byte, []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan []byte, 512)
	h.clients[ch] = struct{}{}
	h.everConnected = true
	init, _ := json.Marshal(map[string]any{"t": "init", "config": h.cfg, "state": h.state, "log": h.logs})
	return ch, init
}

func (h *Hub) Unsubscribe(ch chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, ch)
	if len(h.clients) == 0 {
		h.lastLeft = time.Now()
	}
}

func (h *Hub) EverConnected() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.everConnected
}

// IdleFor reports how long there have been no windows connected (0 if one is).
func (h *Hub) IdleFor() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) > 0 || !h.everConnected {
		return 0
	}
	return time.Since(h.lastLeft)
}

func (h *Hub) ExitCode() int {
	s := h.Snapshot()
	if s.Phase == "done" && s.Problems == 0 {
		return 0
	}
	return 1
}
