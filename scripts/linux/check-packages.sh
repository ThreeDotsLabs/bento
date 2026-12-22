#!/bin/sh
# Installs the packages of a release in clean containers as a user would,
# and starts the program: what a distribution refuses, or a library it
# lacks, fails the check.
# usage: check-packages.sh <dist> <image>...
#        TREE=<tree of repos.sh> check-packages.sh <dist> <image>...
#                 also updates from the signed repository there
# Every image runs at once: each mostly waits on its distribution's
# mirrors, so side by side they take as long as the slowest. Their logs
# follow in the order given, once all have ended.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
dist=$(cd "$1" && pwd)
shift
tree=
[ -z "${TREE:-}" ] || tree=$(cd "$TREE" && pwd)
logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT

n=0
for image in "$@"; do
	n=$((n + 1))
	(
		set -- --rm -v "$dist":/dist:ro -v "$here":/scripts:ro
		[ -z "$tree" ] || set -- "$@" -v "$tree":/repo:ro
		if docker run "$@" ${PLATFORM:+--platform "$PLATFORM"} "$image" sh /scripts/check-in-container.sh; then
			echo ok >"$logs/$n.status"
		else
			echo failed >"$logs/$n.status"
		fi
	) >"$logs/$n.log" 2>&1 &
done
wait

n=0
failed=
for image in "$@"; do
	n=$((n + 1))
	echo "== $image"
	cat "$logs/$n.log"
	[ "$(cat "$logs/$n.status" 2>/dev/null)" = ok ] || failed="$failed $image"
done
if [ -n "$failed" ]; then
	echo "check-packages.sh: failed on$failed" >&2
	exit 1
fi
