package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Settings holds only the library choices. No log data is ever stored.
type Settings struct {
	Selected   []string `json:"selected"`   // libraries to refresh
	Known      []string `json:"known"`      // every library seen in Tautulli so far
	IncludeNew bool     `json:"includeNew"` // auto-add libraries that appear later
}

type Store struct {
	mu     sync.Mutex
	path   string
	s      Settings
	exists bool
}

type TLib struct {
	ID   string
	Name string
	Type string
}

type LibView struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Selected bool   `json:"selected"`
	IsNew    bool   `json:"isNew"`
	Missing  bool   `json:"missing"`
}

// Library choices live next to config.ini (C:\ProgramData\MediaRefresh), so
// the window and the background task (which runs as SYSTEM) share them.
// exeSettingsPath is used only if a settings file already sits next to the
// exe (a portable copy). %APPDATA%\MediaRefresh is where versions up to
// 2.3.0 kept them: still read, and moved to the shared folder on next save.
func sharedSettingsPath() string {
	if d := dataDir(); d != "" {
		return filepath.Join(d, "settings.json")
	}
	return ""
}

func exeSettingsPath() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "MediaRefresh.settings.json")
	}
	return ""
}

func appDataSettingsPath() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "MediaRefresh", "settings.json")
	}
	return ""
}

func settingsPaths() []string {
	var paths []string
	for _, p := range []string{exeSettingsPath(), sharedSettingsPath(), appDataSettingsPath()} {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

func LoadStore() *Store {
	st := &Store{}
	for _, p := range settingsPaths() {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var s Settings
		if json.Unmarshal(b, &s) == nil {
			st.s, st.path, st.exists = s, p, true
			break
		}
	}
	return st
}

func (st *Store) saveLocked() error {
	b, _ := json.MarshalIndent(st.s, "", "  ")
	// A portable copy keeps its file; otherwise the shared folder, then the
	// user's own AppData if the shared folder isn't writable.
	var paths []string
	if st.path != "" && st.path == exeSettingsPath() {
		paths = append(paths, st.path)
	}
	for _, p := range []string{sharedSettingsPath(), appDataSettingsPath(), exeSettingsPath()} {
		if p != "" && (len(paths) == 0 || p != paths[0]) {
			paths = append(paths, p)
		}
	}
	var lastErr error = errors.New("no writable location")
	for _, p := range paths {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			lastErr = err
			continue
		}
		st.path = p
		return nil
	}
	return lastErr
}

// Initial is the list shown before Tautulli has been asked.
func (st *Store) Initial(defaults []string) []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.exists {
		return append([]string(nil), st.s.Selected...)
	}
	return append([]string(nil), defaults...)
}

// Resolve works out what to refresh this run from Tautulli's current list,
// auto-adding new libraries when that's switched on. Returns the selection
// and any libraries that were added automatically.
func (st *Store) Resolve(all []TLib, defaults []string) (selected, added []string, err error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.exists {
		// First run: start from the built-in list; everything Tautulli has
		// today counts as already seen, so only libraries created later are "new".
		st.s = Settings{Selected: append([]string(nil), defaults...), IncludeNew: true}
		for _, l := range all {
			st.s.Known = append(st.s.Known, l.Name)
		}
		st.exists = true
		err = st.saveLocked()
		return append([]string(nil), st.s.Selected...), nil, err
	}
	known := toSet(st.s.Known)
	sel := toSet(st.s.Selected)
	changed := false
	for _, l := range all {
		if known[l.Name] {
			continue
		}
		known[l.Name] = true
		st.s.Known = append(st.s.Known, l.Name)
		changed = true
		if st.s.IncludeNew && !sel[l.Name] {
			sel[l.Name] = true
			st.s.Selected = append(st.s.Selected, l.Name)
			added = append(added, l.Name)
		}
	}
	if changed {
		err = st.saveLocked()
	}
	return append([]string(nil), st.s.Selected...), added, err
}

// View builds the editor list: every Tautulli library, plus any selected
// library Tautulli no longer has (so it can be unticked).
func (st *Store) View(all []TLib, defaults []string) ([]LibView, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	selected, includeNew := defaults, true
	var known map[string]bool
	if st.exists {
		selected, includeNew = st.s.Selected, st.s.IncludeNew
		known = toSet(st.s.Known)
	}
	sel := toSet(selected)
	seen := map[string]bool{}
	var out []LibView
	for _, l := range all {
		seen[l.Name] = true
		isNew := known != nil && !known[l.Name]
		out = append(out, LibView{
			Name: l.Name, Type: l.Type,
			Selected: sel[l.Name] || (isNew && includeNew),
			IsNew:    isNew,
		})
	}
	for _, n := range selected {
		if !seen[n] {
			out = append(out, LibView{Name: n, Selected: true, Missing: true})
		}
	}
	return out, includeNew
}

// Save stores a new selection. allNames is everything the editor showed from
// Tautulli, which is recorded as "seen".
func (st *Store) Save(selected, allNames []string, includeNew bool) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	known := toSet(st.s.Known)
	for _, n := range allNames {
		if !known[n] {
			known[n] = true
			st.s.Known = append(st.s.Known, n)
		}
	}
	st.s.Selected = append([]string(nil), selected...)
	st.s.IncludeNew = includeNew
	st.exists = true
	return st.saveLocked()
}

func toSet(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// orderLibs puts the chosen names in Tautulli's order, with any that Tautulli
// doesn't have at the end.
func orderLibs(names []string, all []TLib) []string {
	want := toSet(names)
	var out []string
	seen := map[string]bool{}
	for _, l := range all {
		if want[l.Name] && !seen[l.Name] {
			out = append(out, l.Name)
			seen[l.Name] = true
		}
	}
	for _, n := range names {
		if !seen[n] {
			out = append(out, n)
			seen[n] = true
		}
	}
	return out
}
