//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const createNoWindow = 0x08000000

func browserPath() string {
	var bases []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if v := os.Getenv(env); v != "" {
			bases = append(bases, v)
		}
	}
	for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, b := range bases {
			p := filepath.Join(b, rel)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// openUI shows the app in an Edge (or Chrome) app window using a throwaway
// profile, which is deleted when the app exits.
func openUI(url string) (func(), bool) {
	cleanupOldProfiles()

	exe := browserPath()
	if exe == "" {
		// No Edge/Chrome: fall back to the default browser.
		c := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		if err := c.Start(); err != nil {
			return func() {}, false
		}
		return func() {}, true
	}

	profile, err := os.MkdirTemp("", "MediaRefresh-ui-")
	if err != nil {
		return func() {}, false
	}
	cmd := exec.Command(exe,
		"--app="+url,
		"--user-data-dir="+profile,
		"--window-size=1080,780",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-sync",
		"--disable-extensions",
		"--disable-background-mode",
		"--disable-component-update",
		"--disable-features=Translate,msEdgeSidebarV2,msHubApps,msUndersideButton",
	)
	if err := cmd.Start(); err != nil {
		os.RemoveAll(profile)
		return func() {}, false
	}

	closeFn := func() {
		if cmd.Process != nil {
			k := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(cmd.Process.Pid))
			k.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
			k.Run()
			cmd.Process.Kill()
		}
		// Browser helper processes can hold files for a moment after exit.
		for i := 0; i < 20; i++ {
			if os.RemoveAll(profile) == nil {
				if _, err := os.Stat(profile); os.IsNotExist(err) {
					return
				}
			}
			time.Sleep(400 * time.Millisecond)
		}
	}
	return closeFn, true
}

// cleanupOldProfiles removes leftovers from earlier runs that couldn't be
// deleted at exit (only ones older than a few hours, so a running copy is safe).
func cleanupOldProfiles() {
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "MediaRefresh-ui-*"))
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && fi.IsDir() && time.Since(fi.ModTime()) > 6*time.Hour {
			os.RemoveAll(m)
		}
	}
}

func openFolder(dir string) error {
	return exec.Command("explorer.exe", dir).Start()
}

// scheduledTask reads the background task that setup creates, if there is one.
// The task runs as SYSTEM, so a normal user may not be allowed to read it;
// the schedule setup saved in the registry still says what was set up.
func scheduledTask() *TaskInfo {
	hidden := func(name string, args ...string) ([]byte, error) {
		c := exec.Command(name, args...)
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		return c.Output()
	}
	var sched string
	if out, err := hidden("reg", "query", `HKLM\Software\Microsoft\Windows\CurrentVersion\Uninstall\cVaMediaRefresh`); err == nil {
		sched = parseRegSchedule(string(out))
	}
	var info *TaskInfo
	if out, err := hidden("schtasks", "/Query", "/TN", scheduledTaskName, "/FO", "CSV", "/NH"); err == nil {
		info = parseTaskCSV(string(out))
	}
	switch {
	case info != nil:
		info.Schedule = sched
	case sched != "":
		info = &TaskInfo{Schedule: sched}
	}
	return info
}

func fatal(title, msg string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	mb := user32.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(strings.TrimSpace(msg))
	const mbIconError = 0x10
	mb.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
	os.Exit(2)
}
