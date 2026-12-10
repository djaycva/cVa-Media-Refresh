package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPlexScanning(t *testing.T) {
	// Plex has sent refreshing as a bool, a number and a string.
	body := `{"MediaContainer":{"size":4,"Directory":[
		{"title":"Movies","refreshing":true},
		{"title":"TV Shows","refreshing":false},
		{"title":"Music","refreshing":"1"},
		{"title":"Photos","refreshing":0}]}}`
	var gotToken, gotAccept, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken, gotAccept, gotQuery = r.Header.Get("X-Plex-Token"), r.Header.Get("Accept"), r.URL.RawQuery
		if r.URL.Path != "/library/sections" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()

	busy, err := plexScanning(srv.Client(), srv.URL+"/", "tok")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Movies", "Music"}; !reflect.DeepEqual(busy, want) {
		t.Errorf("busy = %v, want %v", busy, want)
	}
	if gotToken != "tok" || gotAccept != "application/json" {
		t.Errorf("token=%q accept=%q", gotToken, gotAccept)
	}
	if strings.Contains(gotQuery, "tok") {
		t.Errorf("token leaked into the URL: %q", gotQuery)
	}
}

func TestPlexScanningErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	if _, err := plexScanning(srv.Client(), srv.URL, "bad"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("want a 401 error, got %v", err)
	}
	if _, err := plexScanning(srv.Client(), srv.URL, ""); !errors.Is(err, errNoPlexToken) {
		t.Errorf("want errNoPlexToken, got %v", err)
	}
}

// script returns a poll func that plays back the given results, repeating the last.
func script(steps ...any) func() ([]string, error) {
	i := 0
	return func() ([]string, error) {
		s := steps[i]
		if i < len(steps)-1 {
			i++
		}
		if err, ok := s.(error); ok {
			return nil, err
		}
		return s.([]string), nil
	}
}

func testWatch(poll func() ([]string, error)) scanWatch {
	return scanWatch{
		poll: poll, tick: time.Millisecond, every: time.Millisecond,
		grace: 50 * time.Millisecond, max: 2 * time.Second, maxFails: 3,
		update: func(time.Duration, []string, bool) {},
	}
}

func TestWatchScan(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name string
		poll func() ([]string, error)
		max  time.Duration
		want watchResult
	}{
		{"scans then stops", script([]string{}, []string{"A", "B"}, []string{"B"}, []string{}), 0, watchDone},
		{"never scans", script([]string{}), 0, watchQuick},
		{"one blip is tolerated", script([]string{"A"}, boom, []string{}), 0, watchDone},
		{"Plex unreachable", script(boom), 0, watchFailed},
		{"still scanning at max", script([]string{"A"}), 30 * time.Millisecond, watchTimeout},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := testWatch(c.poll)
			if c.max > 0 {
				w.max = c.max
			}
			got, _, _ := w.watch(make(chan struct{}))
			if got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestWatchScanSkip(t *testing.T) {
	skip := make(chan struct{})
	close(skip)
	w := testWatch(script([]string{"A"}))
	if got, _, _ := w.watch(skip); got != watchSkipped {
		t.Errorf("got %v, want watchSkipped", got)
	}
}

func TestScanningText(t *testing.T) {
	cases := []struct {
		busy []string
		seen bool
		want string
	}{
		{nil, false, "Waiting for Plex to start scanning"},
		{[]string{"Movies"}, true, "Scanning Movies"},
		{[]string{"Movies", "TV"}, true, "Scanning 2 libraries: Movies, TV"},
		{nil, true, "Scan finishing"},
	}
	for _, c := range cases {
		if got := scanningText(c.busy, c.seen); got != c.want {
			t.Errorf("scanningText(%v, %v) = %q, want %q", c.busy, c.seen, got, c.want)
		}
	}
}
