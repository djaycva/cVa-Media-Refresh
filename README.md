# cVa Media Refresh

A small Windows app for the Plex server (PlexBoy). Each run it:

1. Asks Plex to scan all libraries.
2. Watches Plex until the scan has finished (you can skip the wait).
3. Asks Tautulli to refresh its media info for the libraries you pick.

![A finished run: Plex scanned, the wait ended when the scan did, all 11 Tautulli libraries refreshed](docs/screenshots/done.png)

### Smart wait

Instead of a fixed pause, the app asks Plex every 3 seconds which libraries are
still scanning (`/library/sections`, `refreshing`) and moves on as soon as none are.
The Wait card counts up and names the libraries being scanned.

- If no scan shows up within 20 seconds, Plex had nothing long-running to do and
  the app carries on.
- It waits 15 minutes at most (`-wait`), then goes ahead with a warning in the log.
- If Plex can't be asked 3 times in a row, it falls back to the old fixed wait
  for whatever remains of 2 minutes.
- If Plex refused the scan request, there's nothing to wait for, so the wait is skipped.
- `-fixed-wait` (or **Settings > A fixed time**) brings back the plain countdown.

![Waiting for Plex: the Wait card counts up and names the libraries still being scanned](docs/screenshots/running.png)

The window shows progress, a list of libraries and a live log, then closes by itself:
5 seconds after a clean run, or 15 seconds if something went wrong. **Keep open**
stops the countdown. Every log line is also saved to a daily log file, kept for
30 days.

It replaces the old `MediaRefresh.bat` + `Refresh-TautulliMedia.ps1`.

## Install

Download `cVaMediaRefresh-Setup-<version>.exe` from
[Releases](https://github.com/djaycva/cVa-Media-Refresh/releases/latest) (or build it,
see [Build](#build)) and run it. Setup:

- **first install:** asks for the **Plex IP address and token** and the
  **Tautulli IP address and API key**. Type just the IP, e.g. `192.168.1.9`, or
  `IP:port`; Plex defaults to port 32400 and Tautulli to 8181. Full URLs such as
  `https://plex.example.com` work too,
- **update:** shows the saved addresses and asks whether to **keep** the current
  IP addresses, token and API key, or **enter new ones** (addresses prefilled; leave
  the token or key blank to keep the saved one). A silent update (`/S`) keeps them,
- offers to **run in the background on a schedule** (once a day, or every 12, 6, 3
  or 1 hours, from a start time). This creates the Task Scheduler task
  **cVa Media Refresh**, which runs `MediaRefresh.exe -background` as SYSTEM, so it
  works with nobody signed in. Unticking it on a later setup removes the task,
- installs to `C:\Program Files\cVa Media Refresh`,
- adds a Start menu shortcut (desktop shortcut optional) and an entry in
  **Settings > Apps** for uninstalling,
- closes a running copy, and removes an older "Media Refresh" 2.2.0 install.

Windows SmartScreen may warn because the files aren't code-signed:
**More info > Run anyway**.

## Use

Open **cVa Media Refresh** from the Start menu. The refresh starts straight away.

- **Settings** (top right): change the Plex and Tautulli addresses, token, API key and
  the wait. **Test connection** checks both servers before you save. The token and
  key are never shown; leave the box blank to keep the saved one. Settings saved
  here are used by the window and the background task. The panel also shows the
  background schedule's next run.
- **Edit** (Libraries panel): tick the Tautulli libraries to refresh. With
  **Add new libraries automatically** on, libraries added to Tautulli later are
  picked up on the next run.
- **Run again**: another refresh without reopening the app.
- **Copy log** / **Open log folder**: the log for this window, or the saved daily logs.

![The Settings panel: server addresses, saved token and API key, wait mode, and the background schedule](docs/screenshots/settings.png)

### Background runs

`MediaRefresh.exe -background` runs one refresh with no window, writes to the log
file and exits: code 0 when everything worked, 1 otherwise, 2 for bad options.
Setup can schedule it for you; to schedule it yourself, point Task Scheduler at
`C:\Program Files\cVa Media Refresh\MediaRefresh.exe` with the argument `-background`.
Without `-background` the window opens and closes itself when the refresh is done.

### Logs

Each run is appended to `C:\ProgramData\MediaRefresh\logs\MediaRefresh-YYYY-MM-DD.log`
(the window's and the background task's runs alike). Files more than 30 days
old are deleted when the app starts. If that folder can't be written, logs go to
`%LOCALAPPDATA%\MediaRefresh\logs`.

### Options

Options override the saved settings for that run.

| Option | Default | |
|---|---|---|
| `-plex-url` | from setup | Plex server (`IP`, `IP:port` or full URL) |
| `-plex-token` | from setup | Plex token |
| `-tautulli-url` | from setup | Tautulli (`IP`, `IP:port` or full URL; `/home` is fine) |
| `-tautulli-key` | from setup | Tautulli API key |
| `-wait` | `900` | Most seconds to wait for the Plex scan to finish (with `-fixed-wait`: seconds to wait, default `120`) |
| `-fixed-wait` | off | Wait a fixed time instead of watching the Plex scan |
| `-libraries` | saved choice | Comma-separated libraries for this run only |
| `-keepopen` | off | Don't close the window after the refresh |
| `-background` | off | No window: run once, log to file, exit |

`-autoclose` and `-nopause` from older versions are still accepted (closing is now the default).

### Where things are kept

Everything is in `C:\ProgramData\MediaRefresh`, shared by every account and by the
background task:

| What | File | Uninstall |
|---|---|---|
| Plex/Tautulli addresses, token, API key, wait | `config.ini` (setup and Settings) | removed |
| Library choices | `settings.json` | kept |
| Logs | `logs\MediaRefresh-YYYY-MM-DD.log`, 30 days | removed |

Setup lets the Users group change this folder so the Settings panel can save. That
means any account on the PC can read and change the token and API key, which is fine
for a dedicated server PC. Library choices kept in `%APPDATA%\MediaRefresh` by 2.3.0
are still read, and move to the shared folder the next time they're saved. A
portable copy that has `MediaRefresh.settings.json` next to the exe keeps using
that file for library choices.

## How it works

The exe is a Go program with no dependencies and no keys built in. It serves its
interface on a random `127.0.0.1` port (protected by a random token in the URL)
and opens it in a Microsoft Edge app window using a temporary profile, which is
deleted on exit. If Edge isn't installed it uses Chrome, then the default browser.

| File | |
|---|---|
| `main.go` | Options, startup, closing the app |
| `config.go` | Reads and writes `config.ini` |
| `runner.go` | The refresh: Plex call, wait, Tautulli calls |
| `scanwatch.go` | Smart wait: asks Plex which libraries are still scanning |
| `appsettings.go` | Settings panel: load, check, save, test connection |
| `logfile.go` | Daily log files, 30-day clean-up |
| `hub.go` | Current state and in-memory log, pushed to the window |
| `server.go` | Local web server and API used by the window |
| `settings.go` | Saved library choices |
| `autoclose.go` | Countdown after a refresh |
| `launch_windows.go` | Opens the Edge app window, cleans up its profile |
| `ui/index.html` | The interface (HTML, CSS, JS in one file) |
| `resources/` | Icon, manifest, version info; `make_icon.py` redraws the icon |
| `installer/MediaRefresh.nsi` | Installer script (NSIS 3) |
| `test/mock_server.py` | Fake Plex/Tautulli for testing |

## Build

**Windows** (needs Go; NSIS for the installer):

```powershell
winget install GoLang.Go
winget install NSIS.NSIS
.\build.ps1
```

**Linux / WSL** (also refreshes the icon and version resources):

```bash
sudo apt install golang llvm nsis
./build.sh
```

Both write to `dist\`. To release a new version, change `VERSION`, run
`build.sh` once so the exe's version info matches, then commit.

### Test without touching the real servers

```bash
python3 test/mock_server.py 32400 requests.log &
python3 test/mock_server.py 8282 requests.log &
go build -o mr . && ./mr -plex-url http://127.0.0.1:32400 -plex-token test \
  -tautulli-url http://127.0.0.1:8282 -tautulli-key test
```

Or point `MEDIAREFRESH_CONFIG` at a test `config.ini`; library choices and logs
then go next to it, so a test never touches the real ones. On Linux the app prints
the URL to open instead of launching Edge. Create a file named `add_kids` next to
the mock to make a new "Kids" library appear. After a scan request the mock Plex
reports libraries as scanning for `MOCK_SCAN_SECS` seconds (default 10; `0` = nothing
to scan). Unit tests: `go test ./...`.
