package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Runner struct {
	cfg     Config
	hub     *Hub
	store   *Store
	mu      sync.Mutex
	running bool
	skip    chan struct{}
	done    chan struct{}
}

func NewRunner(cfg Config, hub *Hub, store *Store) *Runner {
	return &Runner{cfg: cfg, hub: hub, store: store, done: make(chan struct{}, 4)}
}

func (r *Runner) Done() <-chan struct{} { return r.done }

// Config is the current settings; a run takes a copy when it starts.
func (r *Runner) Config() Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg
}

// SetConfig changes the settings used from the next run on.
func (r *Runner) SetConfig(c Config) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cfg = c
}

func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// Start begins a run; returns false if one is already in progress.
func (r *Runner) Start() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return false
	}
	r.running = true
	r.skip = make(chan struct{})
	go r.run(r.skip)
	return true
}

func (r *Runner) Skip() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.skip != nil {
		select {
		case <-r.skip:
		default:
			close(r.skip)
		}
	}
}

func (r *Runner) run(skip chan struct{}) {
	defer func() {
		r.mu.Lock()
		r.running = false
		r.mu.Unlock()
		r.done <- struct{}{}
	}()

	cfg, hub := r.Config(), r.hub
	var runNo int
	hub.Update(func(s *State) {
		s.Run++
		runNo = s.Run
		s.Running = true
		s.Phase = "plex"
		s.Problems = 0
		s.Plex = Step{Status: "running", Detail: "Sending scan request"}
		s.WaitTotal, s.WaitLeft, s.WaitStatus = cfg.Wait, cfg.Wait, "pending"
		s.WaitMode, s.WaitElapsed, s.WaitDetail = waitModeOf(cfg), 0, ""
		names := r.libNames()
		s.Libs = pendingLibs(names)
		s.Tautulli = Step{Status: "pending", Detail: libCount(len(names))}
	})
	if runNo > 1 {
		hub.Log("sep", "Run %d", runNo)
	}

	problems := 0

	// 1. Plex
	hub.Log("info", "Asking Plex to scan all libraries")
	plexOK := true
	if err := refreshPlex(cfg.PlexURL, cfg.PlexToken); err != nil {
		problems++
		plexOK = false
		hub.Log("error", "Plex didn't accept the scan request: %v", err)
		hub.Update(func(s *State) { s.Plex = Step{Status: "error", Detail: shortErr(err)}; s.Problems = problems })
	} else {
		hub.Log("ok", "Plex started scanning all libraries")
		hub.Update(func(s *State) { s.Plex = Step{Status: "ok", Detail: "Scan started"} })
	}

	// 2. Wait
	switch {
	case cfg.Wait <= 0:
		hub.Update(func(s *State) { s.WaitStatus = "skipped"; s.WaitLeft = 0; s.WaitDetail = "No wait set" })
	case !plexOK:
		hub.Log("info", "Not waiting, as Plex isn't scanning")
		hub.Update(func(s *State) { s.WaitStatus = "skipped"; s.WaitLeft = 0; s.WaitDetail = "Plex isn't scanning" })
	case cfg.FixedWait:
		r.waitFixed(time.Duration(cfg.Wait)*time.Second, skip,
			fmt.Sprintf("Waiting %d %s for Plex to finish scanning", cfg.Wait, plural(cfg.Wait, "second", "seconds")))
	default:
		r.waitSmart(cfg, skip)
	}

	// 3. Tautulli
	hub.Log("info", "Refreshing Tautulli media info")
	hub.Update(func(s *State) {
		s.Phase = "tautulli"
		s.Tautulli = Step{Status: "running", Detail: "Looking up libraries"}
	})
	libProblems, libOK, n := refreshTautulli(cfg, r.store, hub)
	problems += libProblems

	hub.Update(func(s *State) {
		s.Phase = "done"
		s.Running = false
		s.Problems = problems
		if libProblems == 0 {
			s.Tautulli = Step{Status: "ok", Detail: fmt.Sprintf("All %d refreshed", n)}
		} else if s.Tautulli.Status == "running" {
			s.Tautulli = Step{Status: "error", Detail: fmt.Sprintf("%d of %d refreshed", libOK, n)}
		}
	})
	if problems == 0 {
		hub.Log("ok", "All done")
	} else {
		hub.Log("warn", "Finished with %d %s", problems, plural(problems, "problem", "problems"))
	}
}

// waitFixed is the old behaviour: a plain countdown. Also the fallback when
// Plex can't be asked whether it's still scanning.
func (r *Runner) waitFixed(d time.Duration, skip <-chan struct{}, msg string) {
	hub := r.hub
	secs := int(d.Round(time.Second).Seconds())
	hub.Log("info", "%s", msg)
	hub.Update(func(s *State) {
		s.Phase, s.WaitStatus, s.WaitMode = "wait", "running", "fixed"
		s.WaitTotal, s.WaitLeft, s.WaitDetail = secs, secs, ""
	})
	skipped := fixedWait(d, skip, func(left int) { hub.Update(func(s *State) { s.WaitLeft = left }) })
	if skipped {
		hub.Log("info", "Wait skipped")
	}
	hub.Update(func(s *State) {
		s.WaitLeft = 0
		if skipped {
			s.WaitStatus = "skipped"
		} else {
			s.WaitStatus = "ok"
		}
	})
}

// waitSmart asks Plex every few seconds which libraries are still scanning
// and finishes as soon as none are, or after cfg.Wait seconds at most.
func (r *Runner) waitSmart(cfg Config, skip <-chan struct{}) {
	hub := r.hub
	max := time.Duration(cfg.Wait) * time.Second
	hub.Log("info", "Watching Plex until it finishes scanning (at most %s)", fmtClock(max))
	hub.Update(func(s *State) {
		s.Phase, s.WaitStatus, s.WaitMode = "wait", "running", "smart"
		s.WaitElapsed, s.WaitDetail = 0, scanningText(nil, false)
	})
	client := &http.Client{Timeout: 10 * time.Second}
	var lastBusy string
	w := scanWatch{
		poll:     func() ([]string, error) { return plexScanning(client, cfg.PlexURL, cfg.PlexToken) },
		tick:     time.Second,
		every:    scanPollEvery,
		grace:    scanGrace,
		max:      max,
		maxFails: 3,
		update: func(elapsed time.Duration, busy []string, seen bool) {
			if b := strings.Join(busy, ", "); b != lastBusy {
				lastBusy = b
				if b != "" {
					hub.Log("info", "Plex is scanning: %s", b)
				}
			}
			secs := int(elapsed.Round(time.Second).Seconds())
			hub.Update(func(s *State) { s.WaitElapsed = secs; s.WaitDetail = scanningText(busy, seen) })
		},
	}
	res, elapsed, err := w.watch(skip)
	secs := int(elapsed.Round(time.Second).Seconds())

	status, detail := "ok", ""
	switch res {
	case watchDone:
		hub.Log("ok", "Plex finished scanning after %s", fmtClock(elapsed))
		detail = "Plex finished scanning"
	case watchQuick:
		hub.Log("ok", "Plex finished scanning (nothing long-running to wait for)")
		detail = "Plex finished scanning quickly"
	case watchSkipped:
		hub.Log("info", "Wait skipped")
		status, detail = "skipped", "Went straight to Tautulli"
	case watchTimeout:
		hub.Log("warn", "Plex was still scanning after %s; going ahead with Tautulli anyway", fmtClock(elapsed))
		status, detail = "timeout", "Still scanning; went ahead"
	case watchFailed:
		hub.Log("warn", "Couldn't ask Plex whether it's still scanning (%v)", err)
		rest := fallbackWait - elapsed
		if rest > 0 {
			r.waitFixed(rest, skip, fmt.Sprintf("Waiting %s instead", fmtClock(rest)))
			return
		}
	}
	hub.Update(func(s *State) { s.WaitStatus, s.WaitDetail, s.WaitElapsed = status, detail, secs })
}

// libNames is the list to show before Tautulli is asked: the -libraries
// option if given, otherwise the saved selection.
func (r *Runner) libNames() []string {
	if cfg := r.Config(); cfg.LibsFromFlag {
		return append([]string(nil), cfg.Libraries...)
	}
	return r.store.Initial(defaultLibraries)
}

// libTypes remembers each library's type (movie, show, ...) from the last
// time Tautulli was asked, so the list can show the right icon.
var libTypes sync.Map

func pendingLibs(names []string) []LibState {
	out := make([]LibState, 0, len(names))
	for _, n := range names {
		t, _ := libTypes.Load(n)
		typ, _ := t.(string)
		out = append(out, LibState{Name: n, Type: typ, Status: "pending"})
	}
	return out
}

func libCount(n int) string {
	return fmt.Sprintf("%d %s", n, plural(n, "library", "libraries"))
}

// fetchLibraries returns every library Tautulli knows about, in its order.
func fetchLibraries(client *http.Client, cfg Config) ([]TLib, error) {
	data, err := tautulliCall(client, cfg.TautulliURL, cfg.TautulliKey, "get_library_names", nil)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		SectionID   flexID `json:"section_id"`
		SectionName string `json:"section_name"`
		SectionType string `json:"section_type"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("unexpected library list: %v", err)
	}
	out := make([]TLib, 0, len(raw))
	for _, l := range raw {
		out = append(out, TLib{ID: string(l.SectionID), Name: l.SectionName, Type: l.SectionType})
		libTypes.Store(l.SectionName, l.SectionType)
	}
	return out, nil
}

func refreshTautulli(cfg Config, store *Store, hub *Hub) (problems, ok, total int) {
	client := &http.Client{Timeout: 30 * time.Minute} // big libraries can take a while

	all, err := fetchLibraries(client, cfg)
	if err != nil {
		hub.Log("error", "Couldn't get the library list from Tautulli: %v", err)
		hub.Update(func(s *State) {
			s.Tautulli = Step{Status: "error", Detail: shortErr(err)}
			for i := range s.Libs {
				s.Libs[i].Status = "skipped"
			}
			total = len(s.Libs)
		})
		return 1, 0, total
	}

	var names []string
	if cfg.LibsFromFlag {
		names = cfg.Libraries
	} else {
		var added []string
		var serr error
		names, added, serr = store.Resolve(all, defaultLibraries)
		for _, a := range added {
			hub.Log("ok", "New library found in Tautulli: %s (added)", a)
		}
		if serr != nil {
			hub.Log("warn", "Couldn't save library settings: %v", serr)
		}
	}
	names = orderLibs(names, all)
	total = len(names)

	ids := map[string]string{}
	for _, l := range all {
		ids[l.Name] = l.ID
	}
	hub.Update(func(s *State) {
		s.Libs = pendingLibs(names)
		s.Tautulli.Detail = fmt.Sprintf("0 of %d done", total)
	})
	if total == 0 {
		hub.Log("warn", "No libraries are selected. Use Edit in the Libraries panel to pick some.")
		return 1, 0, 0
	}

	finished := 0
	for i, lib := range names {
		i := i
		id := ids[lib]
		if id == "" {
			problems++
			finished++
			hub.Log("warn", "%s: not found in Tautulli", lib)
			hub.Update(func(s *State) {
				s.Libs[i].Status = "missing"
				s.Libs[i].Err = "Not found in Tautulli"
				s.Tautulli.Detail = fmt.Sprintf("%d of %d done", finished, total)
			})
			continue
		}
		hub.Log("info", "Refreshing %s (section %s)", lib, id)
		hub.Update(func(s *State) {
			s.Libs[i].Status = "running"
			s.Libs[i].ID = id
			s.Tautulli.Detail = fmt.Sprintf("%d of %d done", finished, total)
		})
		start := time.Now()
		_, err := tautulliCall(client, cfg.TautulliURL, cfg.TautulliKey, "get_library_media_info",
			url.Values{"section_id": {id}, "refresh": {"true"}})
		secs := int(time.Since(start).Round(time.Second).Seconds())
		finished++
		if err != nil {
			problems++
			hub.Log("error", "%s: %v", lib, err)
			hub.Update(func(s *State) {
				s.Libs[i].Status, s.Libs[i].Err, s.Libs[i].Secs = "error", shortErr(err), secs
				s.Tautulli.Detail = fmt.Sprintf("%d of %d done", finished, total)
			})
			continue
		}
		ok++
		hub.Log("ok", "%s refreshed in %s", lib, fmtSecs(secs))
		hub.Update(func(s *State) {
			s.Libs[i].Status, s.Libs[i].Secs = "ok", secs
			s.Tautulli.Detail = fmt.Sprintf("%d of %d done", finished, total)
		})
	}
	return problems, ok, total
}

// ---- HTTP calls -----------------------------------------------------------

// flexID accepts a JSON number or string (Tautulli has returned both for section_id).
type flexID string

func (f *flexID) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*f = ""
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		*f = flexID(str)
		return nil
	}
	*f = flexID(s)
	return nil
}

// cleanErr drops the request URL from network errors so tokens/keys never
// appear in the window.
func cleanErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

var (
	errNoPlexToken   = errors.New("no Plex token set. Run setup again to add it")
	errNoTautulliKey = errors.New("no Tautulli API key set. Run setup again to add it")
)

func refreshPlex(baseURL, token string) error {
	if token == "" {
		return errNoPlexToken
	}
	q := url.Values{}
	q.Set("X-Plex-Token", token)
	u := strings.TrimRight(baseURL, "/") + "/library/sections/all/refresh?" + q.Encode()

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return cleanErr(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("HTTP 401 (check the Plex token)")
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

// tautulliCall runs one API command and returns the "data" field, or an
// error carrying Tautulli's own message when result != success.
func tautulliCall(client *http.Client, baseURL, apiKey, cmd string, extra url.Values) (json.RawMessage, error) {
	if apiKey == "" {
		return nil, errNoTautulliKey
	}
	q := url.Values{}
	q.Set("apikey", apiKey)
	q.Set("cmd", cmd)
	for k, vs := range extra {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	// Accept the dashboard URL too (e.g. http://localhost:8282/home).
	base := strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/home")
	u := base + "/api/v2?" + q.Encode()

	resp, err := client.Get(u)
	if err != nil {
		return nil, cleanErr(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, cleanErr(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var r struct {
		Response struct {
			Result  string          `json:"result"`
			Message string          `json:"message"`
			Data    json.RawMessage `json:"data"`
		} `json:"response"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("unexpected response: %w", err)
	}
	if r.Response.Result != "success" {
		msg := r.Response.Message
		if msg == "" {
			msg = "result=" + r.Response.Result
		}
		return nil, errors.New(msg)
	}
	return r.Response.Data, nil
}

// ---- small helpers --------------------------------------------------------

func shortErr(err error) string {
	if errors.Is(err, errNoPlexToken) {
		return "No Plex token set"
	}
	if errors.Is(err, errNoTautulliKey) {
		return "No Tautulli API key set"
	}
	s := err.Error()
	if strings.Contains(s, "connection refused") || strings.Contains(s, "actively refused") {
		return "Not reachable"
	}
	if strings.Contains(s, "Client.Timeout") || strings.Contains(s, "timeout") {
		return "Timed out"
	}
	if len(s) > 60 {
		s = s[:57] + "..."
	}
	return s
}

func fmtSecs(s int) string {
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%dm %02ds", s/60, s%60)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Host
}
