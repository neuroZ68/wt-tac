#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ASSETS_DIR="$SCRIPT_DIR/assets/nt-map"
ARCH="$(uname -m)"

echo "================================================================"
echo "  WT-TAC - War Thunder AWACS Tactical Map & 3D Replay Studio"
echo "  One-Click Linux Setup & Launcher"
echo "================================================================"
echo

BIN=""
if [[ "$ARCH" == "x86_64" || "$ARCH" == "amd64" ]] && [[ -f "$SCRIPT_DIR/dist/wt-tac-linux-amd64" ]]; then
  BIN="$SCRIPT_DIR/dist/wt-tac-linux-amd64"
  chmod +x "$BIN"
elif [[ -f "$SCRIPT_DIR/dist/wt-tac-linux-$ARCH" ]]; then
  BIN="$SCRIPT_DIR/dist/wt-tac-linux-$ARCH"
  chmod +x "$BIN"
else
  echo "[!] No prebuilt binary for architecture '$ARCH'. Checking for Go to build from source..."
  if ! command -v go >/dev/null 2>&1; then
    echo "[ERROR] Go 1.25+ is required to compile for '$ARCH' (https://go.dev/dl/)."
    exit 1
  fi
  mkdir -p "$SCRIPT_DIR/dist"
  BIN="$SCRIPT_DIR/dist/wt-tac-linux-$ARCH"
  echo "[*] Building $BIN (zero-CGO)..."
  (cd "$SCRIPT_DIR" && CGO_ENABLED=0 go build -ldflags="-s -w" -o "$BIN" ./cmd/wt-tac)
  chmod +x "$BIN"
fi

# Install user-local launcher (~/.local/bin/wt-tac) without requiring sudo
LOCAL_BIN="$HOME/.local/bin"
mkdir -p "$LOCAL_BIN"
WRAPPER="$LOCAL_BIN/wt-tac"
cat > "$WRAPPER" <<EOF
#!/usr/bin/env bash
exec "$BIN" --assets "$ASSETS_DIR" "\$@"
EOF
chmod +x "$WRAPPER"
echo "[+] Installed CLI command: $WRAPPER"

# Install desktop menu entry (~/.local/share/applications/wt-tac.desktop)
APP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
mkdir -p "$APP_DIR"
DESKTOP_FILE="$APP_DIR/wt-tac.desktop"
cat > "$DESKTOP_FILE" <<EOF
[Desktop Entry]
Version=1.0
Type=Application
Name=WT-TAC
Comment=War Thunder AWACS Tactical Map & 3D Replay Studio
Exec=$WRAPPER serve
Path=$SCRIPT_DIR
Terminal=true
Categories=Game;Utility;
EOF
chmod +x "$DESKTOP_FILE"
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$APP_DIR" >/dev/null 2>&1 || true
fi
echo "[+] Installed app launcher: $DESKTOP_FILE"

echo
echo "[*] Scanning local War Thunder replay folders (Native / Steam / Flatpak / Proton)..."
"$BIN" scan || true

echo
echo "================================================================"
echo "  Web UI:  http://127.0.0.1:8787   (opening in browser...)"
echo "  MCP URL: http://127.0.0.1:8787/mcp"
echo "  CLI:     ~/.local/bin/wt-tac setup-mcp  (Claude / Codex / Antigravity)"
echo "  Tip:     If replays are on a custom drive, set WT_REPLAY_DIR=/path/to/Replays"
echo "  Press Ctrl+C to stop."
echo "================================================================"
echo

exec "$BIN" serve --assets "$ASSETS_DIR" "$@"
