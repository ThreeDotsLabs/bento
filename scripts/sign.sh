#!/bin/sh
# Signs a binary or bundle with the first Apple Development identity in the
# keychain, so macOS privacy grants (Downloads, Documents, ...) survive a
# rebuild: for ad-hoc code TCC remembers the hash, which every build
# changes, but for a certificate it remembers the identifier and the
# certificate. Without an identity it signs ad hoc, as before.
#
# usage: sign.sh <path> [identifier]
# CODESIGN_ID picks the identity (a name or SHA-1) instead.
set -eu

path=$1
id=${2:-com.threedotslabs.bento}
identity=${CODESIGN_ID:-$(security find-identity -v -p codesigning 2>/dev/null |
	sed -n 's/^ *[0-9]*) \([0-9A-F]\{40\}\) "Apple Development:.*/\1/p' | head -n1)}

if [ -z "$identity" ]; then
	identity=-
	echo "note: no Apple Development identity, signing ad hoc; macOS will ask for folder access after every rebuild" >&2
fi
codesign --force --sign "$identity" --identifier "$id" "$path"
