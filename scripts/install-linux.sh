#!/usr/bin/env bash
set -euo pipefail

REPO="neuroZ68/wt-tac"
INSTALL_DIR="$HOME/.local/bin"
APP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
ICON_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor/256x256/apps"
DEST="$INSTALL_DIR/wt-tac.AppImage"
WRAPPER="$INSTALL_DIR/wt-tac"

echo "================================================================"
echo "  WT-TAC — One-Line Linux / Steam Deck Installer"
echo "================================================================"

if ! command -v curl >/dev/null 2>&1; then
  echo "[ERROR] curl is required."
  exit 1
fi

JSON="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest")"
TAG="$(printf '%s' "$JSON" | grep -oE '"tag_name"\s*:\s*"[^"]+"' | head -n1 | sed -E 's/.*"([^"]+)"$/\1/')"
APPIMAGE_URL="$(printf '%s' "$JSON" | grep -oE '"browser_download_url"\s*:\s*"[^"]+\.AppImage"' | head -n1 | sed -E 's/.*"([^"]+)"$/\1/')"
SUMS_URL="$(printf '%s' "$JSON" | grep -oE '"browser_download_url"\s*:\s*"[^"]*SHA256SUMS\.txt"' | head -n1 | sed -E 's/.*"([^"]+)"$/\1/')"

if [[ -z "${APPIMAGE_URL:-}" ]]; then
  echo "[ERROR] Could not find an AppImage asset in latest release ($TAG)."
  echo "        Visit https://github.com/${REPO}/releases/latest"
  exit 1
fi

ASSET_NAME="$(basename "$APPIMAGE_URL")"
TMP="$(mktemp -t wt-tac-XXXXXX.AppImage)"
trap 'rm -f "$TMP"' EXIT

echo "[*] Downloading $ASSET_NAME ($TAG)..."
curl -fL --progress-bar "$APPIMAGE_URL" -o "$TMP"

if [[ -n "${SUMS_URL:-}" ]] && command -v sha256sum >/dev/null 2>&1; then
  EXPECTED="$(curl -fsSL "$SUMS_URL" | awk -v f="$ASSET_NAME" '{sub(/^\*/,"",$2); if ($2==f) print $1}' | head -n1)"
  if [[ -n "$EXPECTED" ]]; then
    ACTUAL="$(sha256sum "$TMP" | awk '{print $1}')"
    if [[ "${EXPECTED,,}" != "${ACTUAL,,}" ]]; then
      echo "[ERROR] SHA-256 checksum mismatch! Aborting install."
      exit 1
    fi
    echo "[+] SHA-256 verified."
  fi
fi

mkdir -p "$INSTALL_DIR" "$APP_DIR" "$ICON_DIR"
mv "$TMP" "$DEST"
chmod +x "$DEST"

cat > "$WRAPPER" <<EOF
#!/usr/bin/env bash
exec "$DEST" "\$@"
EOF
chmod +x "$WRAPPER"

curl -fsSL "https://raw.githubusercontent.com/${REPO}/main/packaging/wt-tac-256.png" -o "$ICON_DIR/wt-tac.png" 2>/dev/null || true

cat > "$APP_DIR/wt-tac.desktop" <<EOF
[Desktop Entry]
Version=1.0
Type=Application
Name=WT-TAC
Comment=War Thunder AWACS Tactical Map & 3D Replay Studio
Exec=$DEST serve
Icon=wt-tac
Terminal=false
Categories=Game;Utility;
StartupWMClass=wt-tac
Actions=Browser;

[Desktop Action Browser]
Name=Open WT-TAC in Web Browser
Exec=$DEST serve --web
EOF

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$APP_DIR" >/dev/null 2>&1 || true
fi

echo
echo "[+] Installed WT-TAC $TAG to $DEST"
echo "[+] Launcher added to your application menu (search 'WT-TAC')."
echo "[+] Run 'wt-tac serve --web' anytime if you prefer browser mode."
echo "[*] Starting WT-TAC..."
nohup "$DEST" serve >/dev/null 2>&1 &
