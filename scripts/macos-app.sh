#!/bin/sh
# Builds a macOS app bundle around a copy of the binary, so the app can be
# opened from Launchpad, Spotlight or the Dock, and can post notifications
# whose clicks come back to it.
#
# usage: macos-app.sh <binary> <bundle path>
# VERSION sets the bundle's version (1.0 by default). RELEASE=1 signs it
# for other Macs (scripts/sign.sh). NOTICES names the file cmd/notices
# wrote, which goes into Resources as THIRD_PARTY_NOTICES.txt; a release
# needs it. The usage sentences in Info.plist go
# with scripts/bento.entitlements: macOS shows them when a program in a
# bento tab asks for what the hardened runtime keeps. REGISTER=no leaves
# the bundle out of Launch Services, for a bundle that is only packed
# (a release): opening bento must not find that copy.
set -eu

bin=$1
app=$2
name=$(basename "$app" .app)
id=com.threedotslabs.bento
version=${VERSION:-1.0}

if [ "${RELEASE:-}" = 1 ] && [ -z "${NOTICES:-}" ]; then
	echo "macos-app.sh: a release needs NOTICES, the file go run ./cmd/notices writes" >&2
	exit 1
fi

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

# The licences of what bento is built with, before the bundle is signed.
if [ -n "${NOTICES:-}" ]; then
	cp "$NOTICES" "$app/Contents/Resources/THIRD_PARTY_NOTICES.txt"
fi

# bento is the bundle's main executable, with no script before it:
# Gatekeeper then checks one program, with the notarization ticket
# stapled to the bundle, even with no network at login. A program a
# script exec'd is checked on its own, online, where a release once
# met "Apple could not verify bento" after a restart (2026-12-11). Finder starts apps in /
# with launchd's bare PATH: bento moves to the home folder and puts in
# front what a login shell's /etc/zprofile and Homebrew would
# (cmd/bento startDir, startPath), and reads the user's whole shell
# environment after its first frame; its agents wait for it
# (app.World.AdoptEnv).

# NSLocalNetworkUsageDescription is the sentence macOS shows when it
# asks whether bento may reach the local network (Apple TN3179): an ssh
# bento starts to a machine there is bento's, and without the grant
# fails with "No route to host" while a Terminal's ssh gets through.
# macOS 26.5 records it by the signing identifier, with no designated
# requirement, so an ad hoc rebuild finds the same record (seen
# 2026-12-01); Apple only promises that for a certificate's signature
# (sign.sh).
cat >"$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>$name</string>
	<key>CFBundleDisplayName</key><string>$name</string>
	<key>CFBundleIdentifier</key><string>$id</string>
	<key>CFBundleExecutable</key><string>bento</string>
	<key>CFBundleIconFile</key><string>icon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleVersion</key><string>$version</string>
	<key>CFBundleShortVersionString</key><string>$version</string>
	<key>LSMinimumSystemVersion</key><string>12.0</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>NSLocalNetworkUsageDescription</key><string>Bento connects over ssh to the machines you add, and some of them are on your local network.</string>
	<key>NSAppleEventsUsageDescription</key><string>Bento shows files in Finder, and a program running in a bento tab may want to control another app.</string>
	<key>NSMicrophoneUsageDescription</key><string>A program running in a bento tab wants to use the microphone.</string>
	<key>NSCameraUsageDescription</key><string>A program running in a bento tab wants to use the camera.</string>
	<key>NSContactsUsageDescription</key><string>A program running in a bento tab wants to read your contacts.</string>
	<key>NSCalendarsUsageDescription</key><string>A program running in a bento tab wants to read your calendars.</string>
	<key>NSLocationUsageDescription</key><string>A program running in a bento tab wants to know your location.</string>
	<key>NSPhotoLibraryUsageDescription</key><string>A program running in a bento tab wants to read your photos.</string>
</dict>
</plist>
PLIST

# Sign the binary under the bundle's identifier: the notification daemon
# knows a process by its signature, and refuses one signed as Go's linker
# names it ("bento-<hash>"). sign.sh uses a development certificate
# when there is one, so folder access granted to the app survives an
# update; Build & Restart signs ad hoc (ADHOC=1), asking for no password.
"$(dirname "$0")/sign.sh" "$app/Contents/MacOS/bento" "$id"
"$(dirname "$0")/sign.sh" "$app" "$id"

# Make Launchpad and Spotlight pick up the new bundle and icon now.
if [ "${REGISTER:-yes}" != no ]; then
	/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -f "$app" || true
	touch "$app"
fi
echo "installed $app"
