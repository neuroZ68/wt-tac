#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-1.2.0}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
APPDIR="$ROOT/build/WT-TAC.AppDir"
OUT="$ROOT/dist/WT-TAC-v${VERSION}-x86_64.AppImage"

rm -rf "$APPDIR"
mkdir -p "$APPDIR/usr/bin" "$APPDIR/usr/share/wt-tac/assets" "$APPDIR/usr/share/icons/hicolor/256x256/apps"

cp "$ROOT/dist/wt-tac-linux-amd64" "$APPDIR/usr/bin/wt-tac"
chmod +x "$APPDIR/usr/bin/wt-tac"
cp -a "$ROOT/assets/nt-map" "$APPDIR/usr/share/wt-tac/assets/nt-map"
cp "$ROOT/packaging/wt-tac-256.png" "$APPDIR/wt-tac.png"
cp "$ROOT/packaging/wt-tac-256.png" "$APPDIR/usr/share/icons/hicolor/256x256/apps/wt-tac.png"

cat > "$APPDIR/wt-tac.desktop" <<'EOF'
[Desktop Entry]
Version=1.0
Type=Application
Name=WT-TAC
Comment=War Thunder AWACS Tactical Map & 3D Replay Studio
Exec=wt-tac serve
Icon=wt-tac
Terminal=false
Categories=Game;Utility;
StartupWMClass=wt-tac
EOF

cat > "$APPDIR/AppRun" <<'EOF'
#!/usr/bin/env bash
SELF="$(readlink -f "$0")"
HERE="${SELF%/*}"
export WT_TAC_ASSETS="$HERE/usr/share/wt-tac/assets/nt-map"
exec "$HERE/usr/bin/wt-tac" "$@"
EOF
chmod +x "$APPDIR/AppRun"

TOOL="${APPIMAGETOOL:-appimagetool}"
if ! command -v "$TOOL" >/dev/null 2>&1; then
  echo "[!] appimagetool not found on PATH; downloading appimagetool-x86_64.AppImage..."
  TOOL="$ROOT/build/appimagetool"
  curl -fsSL "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage" -o "$TOOL"
  chmod +x "$TOOL"
fi

mkdir -p "$ROOT/dist"
ARCH=x86_64 "$TOOL" --appimage-extract-and-run "$APPDIR" "$OUT"
echo "[+] Built $OUT"
