package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Smart wait: instead of a fixed pause, ask Plex every few seconds which
// libraries are still scanning and move on to Tautulli once none are.

// plexScanning returns the titles of the Plex libraries that are scanning now.
func plexScanning(client *http.Client, baseURL, token string) ([]string, error) {
	_, busy, err := plexSections(client, baseURL, token)
	return busy, err
}

// plexSections returns every Plex library title and the ones scanning now.
func plexSections(client *http.Client, baseURL, token string) (titles, busy []string, err error) {
	if token == "" {
		return nil, nil, errNoPlexToken
	}
	req, err := http.NewRequest("GET", strings.TrimRight(baseURL, "/")+"/library/sections", nil)
	if err != nil {
		return nil, nil, err
	}
	// Token in a header, not the URL, so it can't leak into an error message.
	req.Header.Set("X-Plex-Token", token)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, cleanErr(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, nil, cleanErr(err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, nil, errors.New("HTTP 401 (check the Plex token)")
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var r struct {
		MediaContainer struct {
			Directory []struct {
				Title      string   `json:"title"`
				Refreshing flexBool `json:"refreshing"`
			} `json:"Directory"`
		} `json:"MediaContainer"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, nil, fmt.Errorf("unexpected library list from Plex: %v", err)
	}
	busy = []string{}
	for _, d := range r.MediaContainer.Directory {
		titles = append(titles, d.Title)
		if d.Refreshing {
			busy = append(busy, d.Title)
		}
	}
	return titles, busy, nil
}

// flexBool accepts true/false, 1/0 and "1"/"0" (Plex has used all of them).
type flexBool bool

func (f *flexBool) UnmarshalJSON(b []byte) error {
	switch strings.Trim(strings.TrimSpace(string(b)), `"`) {
	case "true", "1":
		*f = true
	default:
		*f = false
	}
	return nil
}

type watchResult int

const (
	watchDone    watchResult = iota // Plex scanned, then stopped
	watchQuick                      // Plex never showed a scan (nothing to do, or it finished between checks)
	watchSkipped                    // Skip wait pressed
	watchTimeout                    // still scanning at the maximum wait
	watchFailed                     // Plex couldn't be asked; caller falls back to a fixed wait
)

type scanWatch struct {
	poll     func() ([]string, error)
	tick     time.Duration // how often the clock updates
	every    time.Duration // how often Plex is asked
	grace    time.Duration // how long to wait for a scan to show up
	max      time.Duration // give up waiting after this long
	maxFails int           // consecutive failed checks before giving up on Plex
	update   func(elapsed time.Duration, busy []string, seen bool)
}

// watch blocks until Plex is done scanning, the wait is skipped, the maximum
// is reached or Plex stops answering. It returns how long it waited.
func (w scanWatch) watch(skip <-chan struct{}) (watchResult, time.Duration, error) {
	start := time.Now()
	t := time.NewTicker(w.tick)
	defer t.Stop()
	var lastPoll time.Time
	var seen bool
	var busy []string
	fails := 0
	for {
		elapsed := time.Since(start)
		if lastPoll.IsZero() || time.Since(lastPoll) >= w.every {
			lastPoll = time.Now()
			b, err := w.poll()
			if err != nil {
				fails++
				if fails >= w.maxFails {
					return watchFailed, elapsed, err
				}
			} else {
				fails = 0
				busy = b
				if len(busy) > 0 {
					seen = true
				} else if seen {
					return watchDone, elapsed, nil
				} else if elapsed >= w.grace {
					return watchQuick, elapsed, nil
				}
			}
		}
		if elapsed >= w.max {
			return watchTimeout, elapsed, nil
		}
		w.update(elapsed, busy, seen)
		select {
		case <-skip:
			return watchSkipped, time.Since(start), nil
		case <-t.C:
		}
	}
}

// fixedWait counts down d (or until skipped), calling left each second.
// Returns true if it was skipped.
func fixedWait(d time.Duration, skip <-chan struct{}, left func(int)) bool {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	end := time.Now().Add(d)
	for {
		select {
		case <-skip:
			return true
		case <-t.C:
			l := int(time.Until(end).Round(time.Second).Seconds())
			if l <= 0 {
				return false
			}
			left(l)
		}
	}
}

func fmtClock(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func scanningText(busy []string, seen bool) string {
	switch {
	case len(busy) == 1:
		return "Scanning " + busy[0]
	case len(busy) > 1:
		return fmt.Sprintf("Scanning %d libraries: %s", len(busy), strings.Join(busy, ", "))
	case seen:
		return "Scan finishing"
	default:
		return "Waiting for Plex to start scanning"
	}
}
