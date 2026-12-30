#!/bin/sh
# check-packages.sh's part inside a container: /dist the release's files,
# /repo the repositories as folders when they are checked too.
set -eu
fail() {
	echo "FAIL: $*" >&2
	exit 1
}
case $(uname -m) in
x86_64) arch=amd64 ;;
aarch64) arch=arm64 ;;
esac
. /etc/os-release
quiet() { "$@" >/tmp/log 2>&1 || { tail -30 /tmp/log >&2; fail "$*"; }; }

# net is quiet for what downloads: a mirror that crawls is given up
# after 4 minutes, and the next try often gets another one.
net() {
	for try in 1 2 3; do
		timeout 240 "$@" >/tmp/log 2>&1 && return 0
		echo "try $try failed: $*" >&2
	done
	tail -30 /tmp/log >&2
	fail "$*"
}

# opens <what> <command>...: bento opens its window, on a virtual
# screen drawn in software. It prints its startup's times with its first
# frame; a window that can't draw that frame ends it at once, so it must
# still run 3 s later.
opens() {
	what=$1
	shift
	mkdir -p /tmp/window
	[ -e /tmp/.X11-unix/X9 ] || { Xvfb :9 -screen 0 1280x800x24 >/tmp/xvfb.log 2>&1 & }
	n=0
	until [ -e /tmp/.X11-unix/X9 ]; do
		n=$((n + 1))
		[ $n -lt 20 ] || { cat /tmp/xvfb.log >&2; fail "no virtual screen"; }
		sleep 0.5
	done
	DO_NOT_TRACK=1 HOME=/tmp/window DISPLAY=:9 LIBGL_ALWAYS_SOFTWARE=1 "$@" --print-startup >/tmp/startup 2>/tmp/window.log &
	pid=$!
	n=0
	until [ -s /tmp/startup ]; do
		n=$((n + 1))
		[ $n -lt 60 ] && kill -0 $pid 2>/dev/null || { tail -20 /tmp/window.log >&2; fail "$what opens no window"; }
		sleep 0.5
	done
	sleep 3
	kill -0 $pid 2>/dev/null || { tail -20 /tmp/window.log >&2; fail "$what opens no window"; }
	kill $pid 2>/dev/null || true
	wait $pid 2>/dev/null || true
}

# works <kind>: the installed bento finds its libraries, answers, and
# knows its package.
works() {
	ldd /usr/bin/bento | grep "not found" && fail "a library is missing"
	# Opened by name as the window opens: ldd doesn't show it. Looked for
	# before anything else of this check can bring it.
	ldconfig -p | grep -q 'libGLESv2\.so\.2 ' || fail "the package doesn't bring OpenGL ES (libGLESv2.so.2)"
	/usr/bin/bento --mac-version | grep -q '"version"' || fail "bento doesn't answer"
	[ "$(cat /usr/lib/bento/package)" = "$1" ] || fail "the package doesn't say it is $1"
	[ -s /usr/share/applications/bento.desktop ] && [ -s /usr/share/icons/hicolor/512x512/apps/bento.png ] || fail "no menu entry or icon"
}

case "$ID ${ID_LIKE:-}" in
*debian*)
	export DEBIAN_FRONTEND=noninteractive
	net apt-get update
	net apt-get install -y --no-install-recommends "/dist/bento-linux-$arch.deb"
	works deb
	if [ -d /repo ]; then
		sed -i 's|https://bento.threedots.tech|file:/repo|' /etc/apt/sources.list.d/bento.sources
		# Only ours: an index apt refuses is an error here, not a warning.
		net apt-get update -o Dir::Etc::sourcelist=/dev/null -o APT::Update::Error-Mode=any
		apt-cache policy bento | grep -q "file:/repo/apt" || fail "apt doesn't see bento in its repository"
		net apt-get install -y --reinstall bento
		works deb
		# That update dropped the lists of every other source where they
		# stand in sources.list (Ubuntu 22.04): read them again.
		net apt-get update
	fi
	net apt-get install -y --no-install-recommends xvfb libgl1-mesa-dri
	;;
*fedora* | *rhel*)
	net dnf install -y --setopt=install_weak_deps=False "/dist/bento-linux-$arch.rpm"
	works rpm
	if [ -d /repo ]; then
		sed -i 's|https://bento.threedots.tech|file:///repo|' /etc/yum.repos.d/bento.repo
		net dnf reinstall -y --refresh bento
		works rpm
		rpm --import /etc/pki/rpm-gpg/RPM-GPG-KEY-bento
		rpm -K "/dist/bento-linux-$arch.rpm" | grep -q "signatures OK" || fail "the .rpm isn't signed"
	fi
	net dnf install -y --setopt=install_weak_deps=False xorg-x11-server-Xvfb mesa-dri-drivers
	;;
*suse*)
	# zypper skips a repository whose mirror times out and then says a
	# library it would bring is missing: refresh first, so a mirror that
	# doesn't answer is retried and named as such.
	net zypper --non-interactive --gpg-auto-import-keys refresh
	net zypper --non-interactive --no-gpg-checks install --no-recommends --allow-unsigned-rpm "/dist/bento-linux-$arch.rpm"
	works rpm
	net zypper --non-interactive install --no-recommends xorg-x11-server-Xvfb Mesa-dri
	;;
*arch*)
	net pacman -Sy --noconfirm --needed --disable-sandbox base-devel
	useradd -m build
	echo 'build ALL=(ALL) NOPASSWD: ALL' >/etc/sudoers.d/build
	version=$(bsdtar -xOf "/dist/bento-linux-$arch.deb" 'control.tar.*' | bsdtar -xOf - ./control | sed -n 's/^Version: //p' | sed 's/-.*//')
	BASE=file:///dist sh /scripts/aur.sh "$version" /dist /home/build/aur
	chown -R build /home/build/aur
	(cd /home/build/aur && su build -c 'makepkg --printsrcinfo' | diff .SRCINFO -) || fail "aur.sh's .SRCINFO isn't makepkg's"
	(cd /home/build/aur && quiet su build -c 'makepkg --nodeps --noconfirm')
	quiet pacman -U --noconfirm --disable-sandbox /home/build/aur/bento-bin-*.pkg.tar.*
	works aur
	net pacman -S --noconfirm --needed --disable-sandbox xorg-server-xvfb mesa
	;;
*) fail "check-packages.sh doesn't know $ID" ;;
esac
opens "the package's bento" /usr/bin/bento

# The AppImage runs from a copy in the user's data folder. A container
# has no FUSE: its runtime unpacks itself instead of mounting.
install -m 0755 "/dist/bento-linux-$arch.AppImage" /tmp/Bento.AppImage
HOME=/tmp/home APPIMAGE_EXTRACT_AND_RUN=1 /tmp/Bento.AppImage --mac-version | grep -q '"version"' || fail "the AppImage doesn't answer"
sum() { sha256sum "$1" 2>/dev/null | cut -d' ' -f1; }
[ "$(sum /tmp/home/.local/share/bento/appimage/bento)" = "$(sum /usr/bin/bento)" ] || fail "the AppImage left no copy of bento"
opens "the AppImage" env APPIMAGE_EXTRACT_AND_RUN=1 /tmp/Bento.AppImage
echo "ok: $PRETTY_NAME $arch"
