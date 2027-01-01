#!/usr/bin/env bash
# Builds dist/WT-TAC.app. Set ARCHS="arm64 amd64" for a universal app. Requires Go 1.26+ and the Xcode command line tools.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

VERSION="${1:-$(sed -nE 's/^[[:space:]]*Version = "([^"]+)".*/\1/p' internal/version/version.go)}"
APP="$ROOT/dist/WT-TAC.app"
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
CONTENTS="$STAGE/WT-TAC.app/Contents"

export MACOSX_DEPLOYMENT_TARGET=13.0
mkdir -p "$CONTENTS/MacOS" "$CONTENTS/Resources/assets"

echo "[*] Building WT-TAC $VERSION..."
V=github.com/wttac/wt-tac/internal/version
BINS=()
for arch in ${ARCHS:-$(go env GOARCH)}; do
  CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" CC="clang -arch ${arch/amd64/x86_64}" go build -trimpath \
    -ldflags="-s -w -X $V.Version=$VERSION -X $V.Commit=$(git rev-parse --short HEAD 2>/dev/null || echo dev)" \
    -o "$STAGE/wt-tac-$arch" ./cmd/wt-tac
  BINS+=("$STAGE/wt-tac-$arch")
done
lipo -create "${BINS[@]}" -output "$CONTENTS/MacOS/wt-tac"

cp packaging/macos/wt-tac.icns LICENSE "$CONTENTS/Resources/"
cp -R assets/nt-map "$CONTENTS/Resources/assets/nt-map"

cat > "$CONTENTS/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>WT-TAC</string>
  <key>CFBundleDisplayName</key><string>WT-TAC</string>
  <key>CFBundleIdentifier</key><string>com.github.wttac.wt-tac</string>
  <key>CFBundleExecutable</key><string>wt-tac</string>
  <key>CFBundleIconFile</key><string>wt-tac</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>$MACOSX_DEPLOYMENT_TARGET</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.utilities</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSAppTransportSecurity</key>
  <dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict>
</plist>
PLIST

# Ad-hoc signature: runs here, but other Macs ask for approval on first launch.
xattr -cr "$STAGE/WT-TAC.app"
codesign --force --sign - "$STAGE/WT-TAC.app"

mkdir -p dist
rm -rf "$APP"
mv "$STAGE/WT-TAC.app" "$APP"
echo "[+] Built $APP"
