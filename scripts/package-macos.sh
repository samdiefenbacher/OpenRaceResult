#!/usr/bin/env bash
# Builds OpenRaceResult.app (universal arm64 + amd64) and a zip of it.
# Run on macOS after `make web`. Usage: scripts/package-macos.sh <version>
set -euo pipefail
VERSION="${1:-dev}"
OUT=dist
APP="$OUT/OpenRaceResult.app"
LDFLAGS="-s -w -X main.version=$VERSION"

mkdir -p "$OUT"
GOOS=darwin GOARCH=arm64 go build -ldflags "$LDFLAGS" -o "$OUT/orr-arm64" .
GOOS=darwin GOARCH=amd64 go build -ldflags "$LDFLAGS" -o "$OUT/orr-amd64" .

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
lipo -create -output "$APP/Contents/MacOS/OpenRaceResult" "$OUT/orr-arm64" "$OUT/orr-amd64"
rm "$OUT/orr-arm64" "$OUT/orr-amd64"

# Icon: build an .icns from the 1024px master.
ICONSET="$OUT/icon.iconset"
mkdir -p "$ICONSET"
for s in 16 32 128 256 512; do
  sips -z $s $s art/logo/icon-1024.png --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) art/logo/icon-1024.png --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/OpenRaceResult.icns"
rm -rf "$ICONSET"

# LSUIElement: runs in the background (no Dock icon); the browser UI is the app.
# Quit it from Settings -> Quit app.
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>OpenRaceResult</string>
  <key>CFBundleDisplayName</key><string>OpenRaceResult</string>
  <key>CFBundleIdentifier</key><string>dev.openraceresult.app</string>
  <key>CFBundleVersion</key><string>${VERSION#v}</string>
  <key>CFBundleShortVersionString</key><string>${VERSION#v}</string>
  <key>CFBundleExecutable</key><string>OpenRaceResult</string>
  <key>CFBundleIconFile</key><string>OpenRaceResult</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST

# Ad-hoc signature so Apple Silicon will run it; users still right-click -> Open the first time.
codesign --force --deep --sign - "$APP"
(cd "$OUT" && ditto -c -k --keepParent OpenRaceResult.app "OpenRaceResult-macos-$VERSION.zip")
echo "Built $OUT/OpenRaceResult-macos-$VERSION.zip"
