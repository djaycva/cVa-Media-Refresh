//go:build !windows

package main

import (
	"fmt"
	"os"
)

// Non-Windows build is only used for testing: print the URL to open.
func openUI(url string) (func(), bool) {
	fmt.Println("UI:", url)
	return func() {}, true
}

func openFolder(dir string) error {
	fmt.Println("Log folder:", dir)
	return nil
}

// Task Scheduler is Windows-only.
func scheduledTask() *TaskInfo { return nil }

func fatal(title, msg string) {
	fmt.Fprintln(os.Stderr, title+": "+msg)
	os.Exit(2)
}
