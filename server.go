package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed ui/index.html ui/icon.png ui/fonts/*.woff2
var uiFiles embed.FS

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// startServer serves the UI on a random loopback port. A random token in the
// URL keeps other local web pages from driving it.
func startServer(hub *Hub, runner *Runner, store *Store, closer *AutoCloser) (string, error) {
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}

	authed := func(r *http.Request) bool {
		return r.URL.Query().Get("t") == token || r.Header.Get("X-Token") == token
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || !authed(r) {
			http.NotFound(w, r)
			return
		}
		page, _ := uiFiles.ReadFile("ui/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(page)
	})
	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, r *http.Request) {
		img, _ := uiFiles.ReadFile("ui/icon.png")
		w.Header().Set("Content-Type", "image/png")
		w.Write(img)
	})
	mux.HandleFunc("/fonts/", func(w http.ResponseWriter, r *http.Request) {
		name := path.Base(r.URL.Path)
		data, err := uiFiles.ReadFile("ui/fonts/" + name)
		if err != nil || !strings.HasSuffix(name, ".woff2") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "font/woff2")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(data)
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		ch, init := hub.Subscribe()
		defer hub.Unsubscribe(ch)
		fmt.Fprintf(w, "data: %s\n\n", init)
		fl.Flush()
		ping := time.NewTicker(15 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case msg := <-ch:
				fmt.Fprintf(w, "data: %s\n\n", msg)
				fl.Flush()
			case <-ping.C:
				fmt.Fprint(w, ": ping\n\n")
				fl.Flush()
			}
		}
	})
	mux.HandleFunc("/api/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-Token") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		closer.Cancel()
		if !runner.Start() {
			http.Error(w, "already running", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/keepopen", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-Token") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if closer.Cancel() {
			hub.Log("info", "Staying open")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/skip", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-Token") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		runner.Skip()
		w.WriteHeader(http.StatusNoContent)
	})

	// Library editor: GET lists Tautulli's libraries with the saved choices,
	// POST saves a new selection.
	mux.HandleFunc("/api/libraries", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		cfg := runner.Config()
		switch r.Method {
		case http.MethodGet:
			all, err := fetchLibraries(&http.Client{Timeout: 15 * time.Second}, cfg)
			if err != nil {
				w.WriteHeader(http.StatusBadGateway)
				json.NewEncoder(w).Encode(map[string]string{"error": shortErr(err)})
				return
			}
			libs, includeNew := store.View(all, defaultLibraries)
			json.NewEncoder(w).Encode(map[string]any{
				"libraries": libs, "includeNew": includeNew, "fromFlag": cfg.LibsFromFlag,
			})
		case http.MethodPost:
			var req struct {
				Selected   []string `json:"selected"`
				All        []string `json:"all"`
				IncludeNew bool     `json:"includeNew"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": "bad request"})
				return
			}
			if err := store.Save(req.Selected, req.All, req.IncludeNew); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "Couldn't save settings: " + err.Error()})
				return
			}
			n := len(req.Selected)
			hub.Log("info", "Library selection saved: %s", libCount(n))
			running := runner.Running()
			if !running && !cfg.LibsFromFlag {
				var tl []TLib
				for _, name := range req.All {
					tl = append(tl, TLib{Name: name})
				}
				names := orderLibs(req.Selected, tl)
				hub.Update(func(s *State) {
					s.Libs = pendingLibs(names)
					if s.Phase == "done" || s.Phase == "idle" {
						s.Tautulli.Detail = libCount(len(names))
					}
				})
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "running": running})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Settings panel. GET never includes the token or API key.
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		switch r.Method {
		case http.MethodGet:
			json.NewEncoder(w).Encode(settingsView(runner.Config(), hub.book))
		case http.MethodPost:
			var f SettingsForm
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&f); err != nil {
				writeErr(w, http.StatusBadRequest, "bad request")
				return
			}
			fc, err := f.resolve(runner.Config())
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := saveFileConfig(fc); err != nil {
				writeErr(w, http.StatusInternalServerError,
					"Couldn't save to "+fc.Path+" ("+shortErr(err)+"). Run setup again to fix the folder's permissions.")
				return
			}
			c := applyFileConfig(runner.Config(), fc)
			runner.SetConfig(c)
			hub.SetConfig(c)
			hub.Log("info", "Settings saved (Plex %s, Tautulli %s)", hostOf(c.PlexURL), hostOf(c.TautulliURL))
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "running": runner.Running()})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/settings/test", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-Token") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var f SettingsForm
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&f); err != nil {
			writeErr(w, http.StatusBadRequest, "bad request")
			return
		}
		fc, err := f.resolve(runner.Config())
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		plex, taut := testConnections(applyFileConfig(runner.Config(), fc))
		json.NewEncoder(w).Encode(map[string]any{"plex": plex, "tautulli": taut})
	})
	mux.HandleFunc("/api/openlogs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("X-Token") != token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if d := hub.book.Dir(); d == "" || openFolder(d) != nil {
			http.Error(w, "no log folder", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	go http.Serve(ln, mux)
	return fmt.Sprintf("http://%s/?t=%s", ln.Addr().String(), token), nil
}
