package main

import (
	"math"
	"sync"
	"time"
)

// AutoCloser counts down after a refresh finishes and tells main when to
// close. Keep open, Run again and opening the library editor all cancel it.
type AutoCloser struct {
	mu       sync.Mutex
	hub      *Hub
	active   bool
	deadline time.Time
	lastLeft int
}

func (a *AutoCloser) Start(secs int) {
	a.mu.Lock()
	a.active = true
	a.deadline = time.Now().Add(time.Duration(secs) * time.Second)
	a.lastLeft = secs
	a.mu.Unlock()
	a.hub.Update(func(s *State) { s.CloseIn = secs })
}

// Cancel stops a running countdown. Returns true if one was running.
func (a *AutoCloser) Cancel() bool {
	a.mu.Lock()
	was := a.active
	a.active = false
	a.mu.Unlock()
	if was {
		a.hub.Update(func(s *State) { s.CloseIn = 0 })
	}
	return was
}

// Expired updates the visible countdown and reports when it reaches zero.
func (a *AutoCloser) Expired() bool {
	a.mu.Lock()
	if !a.active {
		a.mu.Unlock()
		return false
	}
	left := int(math.Ceil(time.Until(a.deadline).Seconds()))
	if left <= 0 {
		a.active = false
		a.mu.Unlock()
		return true
	}
	changed := left != a.lastLeft
	a.lastLeft = left
	a.mu.Unlock()
	if changed {
		a.hub.Update(func(s *State) { s.CloseIn = left })
	}
	return false
}
