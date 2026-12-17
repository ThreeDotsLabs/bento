#!/bin/sh
# Installs the packages of a release in clean containers as a user would,
# and starts the program: what a distribution refuses, or a library it
# lacks, stops the release before anything goes out.
# usage: check-packages.sh <dist> <image>...
#        TREE=<tree of repos.sh> check-packages.sh <dist> <image>...
#                 also updates from the signed repository there
set -eu
here=$(cd "$(dirname "$0")" && pwd)
dist=$(cd "$1" && pwd)
shift
for image in "$@"; do
	echo "== $image"
	set -- --rm -v "$dist":/dist:ro -v "$here":/scripts:ro
	[ -z "${TREE:-}" ] || set -- "$@" -v "$(cd "$TREE" && pwd)":/repo:ro
	docker run "$@" ${PLATFORM:+--platform "$PLATFORM"} "$image" sh /scripts/check-in-container.sh
done
