# Media Refresh

A small Windows app for the Plex server (PlexBoy). Each run it:

1. Asks Plex to scan all libraries.
2. Waits 2 minutes for the scan to finish (you can skip the wait).
3. Asks Tautulli to refresh its media info for the libraries you pick.

The window shows progress, a list of libraries and a live log, then closes by itself:
5 seconds after a clean run, or 15 seconds if something went wrong. **Keep open**
stops the countdown. The log lives only in the window; nothing is written to disk
except your library choices.

It replaces the old `MediaRefresh.bat` + `Refresh-TautulliMedia.ps1`.

## Install

Run `dist\MediaRefresh-Setup-<version>.exe`. It installs to
`C:\Program Files\Media Refresh`, adds a Start menu shortcut (desktop shortcut
optional) and an entry in **Settings > Apps** for uninstalling. Setup closes a
running copy before updating it.

Windows SmartScreen may warn because the files aren't code-signed:
**More info > Run anyway**.

## Use

Open **Media Refresh** from the Start menu. The refresh starts straight away.

- **Edit** (Libraries panel): tick the Tautulli libraries to refresh. With
  **Add new libraries automatically** on, libraries added to Tautulli later are
  picked up on the next run.
- **Run again**: another refresh without reopening the app.
- **Copy log**: copies the log to the clipboard.

### Task Scheduler

Program: `C:\Program Files\Media Refresh\MediaRefresh.exe`. No arguments needed:
the window closes itself when the refresh is done, and the exit code is 0 when
everything worked, 1 otherwise.

### Options

| Option | Default | |
|---|---|---|
| `-plex-url` | `http://192.168.1.9:32400` | Plex server |
| `-plex-token` | from `secrets.go` | Plex token |
| `-tautulli-url` | `http://192.168.1.9:8282` | Tautulli (a `/home` suffix is fine) |
| `-tautulli-key` | from `secrets.go` | Tautulli API key |
| `-wait` | `120` | Seconds between the Plex scan and the Tautulli refresh |
| `-libraries` | saved choice | Comma-separated libraries for this run only |
| `-keepopen` | off | Don't close the window after the refresh |

`-autoclose` and `-nopause` from older versions are still accepted (closing is now the default).

### Where settings are kept

Library choices are saved in `%APPDATA%\MediaRefresh\settings.json`. A portable
copy that already has `MediaRefresh.settings.json` next to the exe keeps using
that file. Uninstalling leaves the settings in place.

## How it works

The exe is a Go program with no dependencies. It serves its interface on a
random `127.0.0.1` port (protected by a random token in the URL) and opens it
in a Microsoft Edge app window using a temporary profile, which is deleted on
exit. If Edge isn't installed it uses Chrome, then the default browser.

| File | |
|---|---|
| `main.go` | Options, startup, closing the app |
| `runner.go` | The refresh: Plex call, wait, Tautulli calls |
| `hub.go` | Current state and in-memory log, pushed to the window |
| `server.go` | Local web server and API used by the window |
| `settings.go` | Saved library choices |
| `autoclose.go` | Countdown after a refresh |
| `launch_windows.go` | Opens the Edge app window, cleans up its profile |
| `ui/index.html` | The interface (HTML, CSS, JS in one file) |
| `secrets.go.example` | Template for your Plex token and Tautulli key |
| `resources/` | Icon, manifest, version info; `make_icon.py` redraws the icon |
| `installer/MediaRefresh.nsi` | Installer script (NSIS 3) |
| `test/mock_server.py` | Fake Plex/Tautulli for testing |

## Build

`secrets.go` holds your Plex token and Tautulli API key and is **not** in git.
On a fresh clone, copy `secrets.go.example` to `secrets.go` and fill it in.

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
go build -o mr . && ./mr -wait 5 -plex-url http://127.0.0.1:32400 -tautulli-url http://127.0.0.1:8282
```

On Linux the app prints the URL to open instead of launching Edge. Create a file
named `add_kids` next to the mock to make a new "Kids" library appear.
