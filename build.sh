#!/usr/bin/env bash
# Builds dist/MediaRefresh.exe and dist/MediaRefresh-Setup-<version>.exe
# from Linux or WSL. Also refreshes the icon/version resources from VERSION.
#
# Needs: Go 1.22+, llvm-windres (or x86_64-w64-mingw32-windres), makensis (NSIS 3)
#   Ubuntu/WSL: sudo apt install golang llvm nsis
set -euo pipefail
cd "$(dirname "$0")"

VERSION="$(tr -d '[:space:]' < VERSION)"
if [ ! -f secrets.go ]; then
  echo "secrets.go is missing: copy secrets.go.example to secrets.go and add your Plex token and Tautulli API key." >&2
  exit 1
fi
IFS=. read -r MAJ MIN PAT <<< "$VERSION"

mkdir -p build dist

# 1. Windows resources (icon, manifest, version info) -> rsrc_windows_amd64.syso
sed -e "s/@VER_COMMA@/${MAJ},${MIN},${PAT},0/g" -e "s/@VER@/${VERSION}/g" resources/app.rc > build/app.rc
sed -e "s/@VER@/${VERSION}/g" resources/app.manifest > build/app.manifest
cp resources/app.ico build/app.ico
if WINDRES="$(command -v llvm-windres || command -v llvm-windres-18 || true)"; [ -n "$WINDRES" ]; then
  (cd build && "$WINDRES" --target=x86_64-w64-mingw32 -O coff -i app.rc -o ../rsrc_windows_amd64.syso)
elif command -v x86_64-w64-mingw32-windres >/dev/null; then
  (cd build && x86_64-w64-mingw32-windres -O coff -i app.rc -o ../rsrc_windows_amd64.syso)
else
  echo "No windres found; keeping the existing rsrc_windows_amd64.syso." >&2
fi

# 2. The app
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=${VERSION}" -o dist/MediaRefresh.exe .
echo "Built dist/MediaRefresh.exe (${VERSION})"

# 3. The installer
if command -v makensis >/dev/null; then
  makensis -V2 -DVERSION="${VERSION}" installer/MediaRefresh.nsi
  echo "Built dist/MediaRefresh-Setup-${VERSION}.exe"
else
  echo "makensis not found; skipped the installer." >&2
fi
