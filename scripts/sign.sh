#!/bin/sh
# Signs a binary or bundle with the first Apple Development identity in the
# keychain (a Developer ID Application one when there is none), so macOS
# privacy grants (Downloads, Documents, ...) survive a rebuild: for ad-hoc
# code TCC remembers the hash, which every build changes, but for a
# certificate it remembers the identifier and the team. Without an
# identity it signs ad hoc, as before.
#
# RELEASE=1 signs for other Macs (a release): only a Developer ID
# Application identity, with the hardened runtime and the secure
# timestamp notarization asks for, and scripts/bento.entitlements.
#
# ADHOC=1 signs ad hoc under the identifier, touching no keychain key, so
# nothing asks for the keychain password (make run, and make app under
# the app menu's Build & Restart); folder grants then last until the
# next build.
#
# usage: sign.sh <path> [identifier]
# CODESIGN_ID picks the identity (a name or SHA-1) instead.
set -eu

path=$1
id=${2:-com.threedotslabs.bento}

# first_identity prints the SHA-1 of the keychain's first valid
# code-signing identity whose name starts with $1.
first_identity() {
	security find-identity -v -p codesigning 2>/dev/null |
		sed -n "s/^ *[0-9]*) \([0-9A-F]\{40\}\) \"$1:.*/\1/p" | head -n1
}

if [ "${RELEASE:-}" = 1 ]; then
	identity=${CODESIGN_ID:-$(first_identity "Developer ID Application")}
	if [ -z "$identity" ]; then
		echo "sign.sh: no Developer ID Application identity in the keychain: a release is signed with one (Xcode › Settings › Accounts › Manage Certificates › + › Developer ID Application)" >&2
		exit 1
	fi
	case $path in
	*.dmg)
		# No program: no runtime, no entitlements.
		codesign --force --sign "$identity" --identifier "$id" --timestamp "$path"
		exit 0
		;;
	esac
	# The entitlements go on the binary and on the bundle too: signing
	# the bundle signs its main executable, bento, again.
	set -- --options runtime --timestamp --entitlements "$(dirname "$0")/bento.entitlements"
	codesign --force --sign "$identity" --identifier "$id" "$@" "$path"
	exit 0
fi

if [ "${ADHOC:-}" = 1 ]; then
	codesign --force --sign - --identifier "$id" "$path"
	exit 0
fi

identity=${CODESIGN_ID:-$(first_identity "Apple Development")}
if [ -z "$identity" ]; then
	identity=$(first_identity "Developer ID Application")
fi
if [ -z "$identity" ]; then
	identity=-
	echo "note: no Apple Development or Developer ID identity, signing ad hoc; macOS will ask for folder access after every rebuild" >&2
fi
codesign --force --sign "$identity" --identifier "$id" "$path"
