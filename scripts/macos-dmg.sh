#!/bin/sh
# Puts Bento.app on the disk image people download: its window says to
# drag Bento to Applications (scripts/dmg: the picture, the volume's icon,
# and window.dsstore, the layout as Finder keeps it).
#
# usage: macos-dmg.sh <Bento.app> <out.dmg>
# RELEASE=1 signs it for other Macs (scripts/sign.sh). The app goes on as
# it is: signed, notarized and stapled before.
set -eu

app=$1
dmg=$2
here=$(cd "$(dirname "$0")" && pwd)

tmp=$(mktemp -d)
mnt=$tmp/mnt
trap 'hdiutil detach "$mnt" -force >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT

# Spotlight or a virus scanner may read a fresh image: it is "busy" then.
again() {
	for try in 1 2 3 4 5; do
		"$@" && return
		sleep 2
	done
	echo "macos-dmg.sh: failed five times: $*" >&2
	exit 1
}

stage=$tmp/stage
mkdir -p "$stage/.background" "$mnt"
ditto "$app" "$stage/Bento.app"
ln -s /Applications "$stage/Applications"
cp "$here/dmg/window.dsstore" "$stage/.DS_Store"
# One picture for both screens: Finder takes the one that fits.
tiffutil -cathidpicheck "$here/dmg/window.png" "$here/dmg/window@2x.png" -out "$stage/.background/window.tiff"

icons=$tmp/volume.iconset
mkdir "$icons"
for s in 16 32 128 256 512; do
	sips -z $s $s "$here/dmg/volume.png" --out "$icons/icon_${s}x${s}.png" >/dev/null
	sips -z $((s * 2)) $((s * 2)) "$here/dmg/volume.png" --out "$icons/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$stage/.VolumeIcon.icns"

# HFS+: Finder shows no picture on an APFS image (macOS 26). The layout
# finds the picture on a volume of this name only.
again hdiutil create -quiet -ov -volname Bento -srcfolder "$stage" -fs HFS+ -format UDRW "$tmp/rw.dmg"
hdiutil attach -quiet -nobrowse -noautoopen -mountpoint "$mnt" "$tmp/rw.dmg"
# The volume has an icon of its own (kHasCustomIcon, 0x0400, in the
# Finder flags of its root).
xattr -wx com.apple.FinderInfo 0000000000000000040000000000000000000000000000000000000000000000 "$mnt"
again hdiutil detach -quiet "$mnt"
rm -f "$dmg"
hdiutil convert -quiet "$tmp/rw.dmg" -format UDZO -imagekey zlib-level=9 -o "$dmg"

if [ "${RELEASE:-}" = 1 ]; then
	"$here/sign.sh" "$dmg" com.threedotslabs.bento.dmg
fi

# What people get: the app untouched, the way to Applications, the layout.
hdiutil attach -quiet -nobrowse -noautoopen -readonly -mountpoint "$mnt" "$dmg"
fail() { echo "macos-dmg.sh: $dmg: $1" >&2; exit 1; }
[ "$(diskutil info -plist "$mnt" | plutil -extract VolumeName raw -o - -)" = Bento ] || fail "its volume isn't named Bento"
[ "$(diskutil info -plist "$mnt" | plutil -extract FilesystemType raw -o - -)" = hfs ] || fail "its volume isn't HFS+"
[ "$(readlink "$mnt/Applications")" = /Applications ] || fail "no way to Applications"
cmp -s "$here/dmg/window.dsstore" "$mnt/.DS_Store" || fail "not our layout"
[ -s "$mnt/.background/window.tiff" ] || fail "no picture"
[ -s "$mnt/.VolumeIcon.icns" ] || fail "no icon"
xattr -px com.apple.FinderInfo "$mnt" | tr -d ' \n' | grep -q '^000000000000000004' || fail "its icon isn't shown"
diff -r "$app" "$mnt/Bento.app" >/dev/null || fail "Bento.app differs from the one it was made of"
again hdiutil detach -quiet "$mnt"
echo "made $dmg"
