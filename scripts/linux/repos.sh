#!/bin/sh
# Signs the .rpm files in dist and writes the apt and dnf repositories'
# signed indexes beside them, every one a file of the GitHub release:
# bento.threedots.tech/apt and /rpm are those files under the paths apt
# and dnf ask for. An index names its
# packages v<version>/<file>, so it never points at another release's.
# tree is the same as folders, what check-packages.sh installs from.
# Needs apt-utils, createrepo-c, gnupg and rpm, and the packages' key in
# GNUPGHOME.
# usage: repos.sh <version> <dist> <tree>
set -eu
version=$1
dist=$(cd "$2" && pwd)
mkdir -p "$3"
tree=$(cd "$3" && pwd)
key=$(gpg --batch --list-secret-keys --with-colons | awk -F: '$1 == "fpr" { print $10; exit }')
[ -n "$key" ] || {
	echo "repos.sh: no secret key in GNUPGHOME" >&2
	exit 1
}

# __gpg: Ubuntu's rpm looks for a gpg2 that Ubuntu doesn't have.
rpm --define "_gpg_name $key" --define "__gpg $(command -v gpg)" --addsign "$dist"/bento-linux-*.rpm

mkdir -p "$tree/apt/v$version" "$tree/rpm/v$version"
cp "$dist"/bento-linux-*.deb "$tree/apt/v$version/"
cp "$dist"/bento-linux-*.rpm "$tree/rpm/v$version/"

(
	cd "$tree/apt"
	apt-ftparchive packages "v$version" >Packages
	gzip -9 --keep --force Packages
	apt-ftparchive -o APT::FTPArchive::Release::Origin=Bento -o APT::FTPArchive::Release::Label=Bento \
		-o "APT::FTPArchive::Release::Architectures=amd64 arm64" release . >/tmp/bento-Release
	gpg --batch --yes --local-user "$key" --clearsign -o InRelease /tmp/bento-Release
	rm -f /tmp/bento-Release
	cp InRelease Packages Packages.gz "$dist/"
)
(
	cd "$tree/rpm"
	# gzip: dnf of RHEL 8's age reads no zstd.
	createrepo_c --quiet --no-database --compress-type gz --general-compress-type gz .
	gpg --batch --yes --local-user "$key" --armor --detach-sign -o repodata/repomd.xml.asc repodata/repomd.xml
	cp repodata/* "$dist/"
)

# The packages join the archives in the checksum file, which the caller
# signs next: the AppImage's update and a check by hand read it.
(cd "$dist" && sha256sum bento-linux-*.deb bento-linux-*.rpm bento-linux-*.AppImage >>bento-linux-checksums.txt)
