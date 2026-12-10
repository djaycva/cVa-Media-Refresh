# cVa Media Refresh

A small Windows app for the Plex server (PlexBoy). Each run it:

1. Asks Plex to scan all libraries.
2. Waits 2 minutes for the scan to finish (you can skip the wait).
3. Asks Tautulli to refresh its media info for the libraries you pick.

The window shows progress, a list of libraries and a live log, then closes by itself:
5 seconds after a clean run, or 15 seconds if something went wrong. **Keep open**
stops the countdown. The log lives only in the window.

It replaces the old `MediaRefresh.bat` + `Refresh-TautulliMedia.ps1`.

## Install

Run `dist\cVaMediaRefresh-Setup-<version>.exe`. Setup:

- asks for the **Plex IP address and token** and the **Tautulli IP address and API key**
  (prefilled when you run setup again). Type just the IP, e.g. `192.168.1.9`, or
  `IP:port`; Plex defaults to port 32400 and Tautulli to 8181. Full URLs such as
  `https://plex.example.com` work too,
- installs to `C:\Program Files\cVa Media Refresh`,
- adds a Start menu shortcut (desktop shortcut optional) and an entry in
  **Settings > Apps** for uninstalling,
- closes a running copy, and removes an older "Media Refresh" 2.2.0 install.

Windows SmartScreen may warn because the files aren't code-signed:
**More info > Run anyway**.

To change the token, key or addresses later, run setup again.

## Use

Open **cVa Media Refresh** from the Start menu. The refresh starts straight away.

- **Edit** (Libraries panel): tick the Tautulli libraries to refresh. With
  **Add new libraries automatically** on, libraries added to Tautulli later are
  picked up on the next run.
- **Run again**: another refresh without reopening the app.
- **Copy log**: copies the log to the clipboard.

### Task Scheduler

Program: `C:\Program Files\cVa Media Refresh\MediaRefresh.exe`. No arguments needed:
the window closes itself when the refresh is done, and the exit code is 0 when
everything worked, 1 otherwise.

### Options

Options override what setup saved.

| Option | Default | |
|---|---|---|
| `-plex-url` | from setup | Plex server (`IP`, `IP:port` or full URL) |
| `-plex-token` | from setup | Plex token |
| `-tautulli-url` | from setup | Tautulli (`IP`, `IP:port` or full URL; `/home` is fine) |
| `-tautulli-key` | from setup | Tautulli API key |
| `-wait` | `120` | Seconds between the Plex scan and the Tautulli refresh |
| `-libraries` | saved choice | Comma-separated libraries for this run only |
| `-keepopen` | off | Don't close the window after the refresh |

`-autoclose` and `-nopause` from older versions are still accepted (closing is now the default).

### Where things are kept

| What | Where |
|---|---|
| Plex/Tautulli IP addresses, token, API key | `C:\ProgramData\MediaRefresh\config.ini`, written by setup and removed by the uninstaller |
| Library choices | `%APPDATA%\MediaRefresh\settings.json` (kept when uninstalling) |

`config.ini` is readable by every account on the PC, so a scheduled task works
under any user. A portable copy that has `MediaRefresh.settings.json` next to the
exe keeps using that file for library choices.

## How it works

The exe is a Go program with no dependencies and no keys built in. It serves its
interface on a random `127.0.0.1` port (protected by a random token in the URL)
and opens it in a Microsoft Edge app window using a temporary profile, which is
deleted on exit. If Edge isn't installed it uses Chrome, then the default browser.

| File | |
|---|---|
| `main.go` | Options, startup, closing the app |
| `config.go` | Reads `config.ini` written by setup |
| `runner.go` | The refresh: Plex call, wait, Tautulli calls |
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
go build -o mr . && ./mr -wait 5 -plex-url http://127.0.0.1:32400 -plex-token test \
  -tautulli-url http://127.0.0.1:8282 -tautulli-key test
```

Or point `MEDIAREFRESH_CONFIG` at a test `config.ini`. On Linux the app prints
the URL to open instead of launching Edge. Create a file named `add_kids` next to
the mock to make a new "Kids" library appear.
