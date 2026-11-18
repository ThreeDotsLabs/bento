#!/bin/sh
# Builds a macOS app bundle around a copy of the binary, so the app can be
# opened from Launchpad, Spotlight or the Dock, and can post notifications
# whose clicks come back to it.
#
# usage: macos-app.sh <binary> <bundle path>
# VERSION sets the bundle's version (1.0 by default). REGISTER=no leaves
# the bundle out of Launch Services, for a bundle that is only zipped
# (a release): opening bento must not find that copy.
set -eu

bin=$1
app=$2
name=$(basename "$app" .app)
id=com.threedotslabs.bento
version=${VERSION:-1.0}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

# The icon: the same PNG the running app sets on its Dock tile.
png=internal/appicon/icon.png
set_=$tmp/icon.iconset
mkdir -p "$set_"
for s in 16 32 128 256 512; do
	sips -z $s $s "$png" --out "$set_/icon_${s}x${s}.png" >/dev/null
	sips -z $((s * 2)) $((s * 2)) "$png" --out "$set_/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$set_" -o "$app/Contents/Resources/icon.icns"

# The binary lives in the bundle: macOS ties a process to the bundle its
# executable is in, and gives notifications only to a bundled app.
cp "$bin" "$app/Contents/MacOS/bento"

# Finder starts apps with launchd's bare PATH, where claude, gh, wt and
# git are missing; a login shell gives the app the profile's PATH (brew).
# Not an interactive one: .zshrc took 0.3-0.5 s before the window, so
# bento reads it after its first frame and its agents wait for it
# (app.World.AdoptEnv). exec keeps the PID, so the Dock still ties the
# window to this bundle.
cat >"$app/Contents/MacOS/launcher" <<'SH'
#!/bin/sh
cd "$HOME"
exec "${SHELL:-/bin/zsh}" -l -c 'exec "$0" "$@"' "$(dirname "$0")/bento" "$@" </dev/null
SH
chmod +x "$app/Contents/MacOS/launcher"

cat >"$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>$name</string>
	<key>CFBundleDisplayName</key><string>$name</string>
	<key>CFBundleIdentifier</key><string>$id</string>
	<key>CFBundleExecutable</key><string>launcher</string>
	<key>CFBundleIconFile</key><string>icon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleVersion</key><string>$version</string>
	<key>CFBundleShortVersionString</key><string>$version</string>
	<key>LSMinimumSystemVersion</key><string>12.0</string>
	<key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST

# Sign the binary under the bundle's identifier: the notification daemon
# knows a process by its signature, and refuses one signed as Go's linker
# names it ("bento-<hash>"). sign.sh uses a development certificate
# when there is one, so folder access granted to the app survives an update.
"$(dirname "$0")/sign.sh" "$app/Contents/MacOS/bento" "$id"
"$(dirname "$0")/sign.sh" "$app" "$id"

# Make Launchpad and Spotlight pick up the new bundle and icon now.
if [ "${REGISTER:-yes}" != no ]; then
	/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$app" || true
	touch "$app"
fi
echo "installed $app"
