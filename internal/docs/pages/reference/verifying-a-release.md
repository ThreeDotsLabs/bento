# Verifying a release

> How Bento releases are built and signed, and how to check a download is ours.

Page: https://bento.threedots.tech/docs/reference/verifying-a-release/

Every Bento release, from 0.2.0 on, is built by GitHub Actions from a signed `vX.Y.Z` tag in this repository ([release.yml](https://github.com/ThreeDotsLabs/bento/blob/main/.github/workflows/release.yml)). No release is built on anyone’s own machine.

## How a release is protected {#how-a-release-is-protected}

Only the release workflow publishes a release. It runs on a `v*` tag, only the maintainers can create those tags, and the signing keys are secrets of a GitHub environment that nothing else can use. This repository takes no pull requests, so no outside code runs in its CI.

Every commit on `main` and every release tag is signed by the maintainer who made it. `main` refuses unsigned commits and force pushes, and a published release’s files can’t be replaced.

Everything the build pulls in from outside is pinned. GitHub Actions are pinned to a commit, the Go image to a digest, Zig and the Wayland headers to a SHA-256, the AppImage runtime to a SHA-256 too, and Go modules to `go.sum`, which `go mod verify` checks before each build. nfpm, which packs the `.deb` and the `.rpm`, is one of those modules and is built from source. libghostty is a static build of a pinned Ghostty commit, kept in `third_party/libghostty`.

Before anything goes out, the workflow checks what it built: Apple’s signature and notarization on the zip people download, and the Linux signature, by running the install script on the release’s own files. If either check fails, nothing is released. After the release is out, the workflow installs each Linux package in clean containers of Debian, Ubuntu, Fedora, AlmaLinux, openSUSE and Arch, from the signed repository where there is one, and starts bento. A package that fails there marks the run as failed; the release stays out.

Three things are not covered yet. The Linux build image installs Debian packages without pinned versions. Nobody rebuilds the prebuilt libghostty to compare it with the copy in this repository. And nothing scans the dependencies for known vulnerabilities on every build.

## Who built it: build provenance {#who-built-it-build-provenance}

Each file of a GitHub release carries a build provenance attestation, signed through Sigstore by the workflow run that built it. It names the repository, the workflow and the commit. With the GitHub CLI:

```sh
gh attestation verify Bento-0.2.0-arm64.zip --repo ThreeDotsLabs/bento
gh attestation verify bento-linux-arm64.tar.gz --repo ThreeDotsLabs/bento
gh attestation verify bento-linux-amd64.deb --repo ThreeDotsLabs/bento
```

Every download at `bento.threedots.tech/dl`, `/apt`, and `/rpm` is the exact file from the GitHub release, served unchanged, with the same SHA-256. `https://bento.threedots.tech/dl/v0.2.0/<file>` is `<file>` of the release `v0.2.0`.

## macOS: Developer ID and notarization {#macos-developer-id-and-notarization}

`Bento.app` is signed with the Developer ID of team `73R7RBM63J` (Robert Laszczak), with the hardened runtime, and notarized by Apple, with the ticket stapled to the app. The release workflow stops before publishing if any of this is missing. To check an installed copy:

```sh
codesign --verify --deep --strict --verbose=2 /Applications/Bento.app
codesign --display --verbose=2 /Applications/Bento.app 2>&1 | grep TeamIdentifier
spctl --assess --type execute --verbose=4 /Applications/Bento.app
```

The last command should say `accepted` and `source=Notarized Developer ID`. Homebrew also checks the download against the SHA-256 written in the cask in [ThreeDotsLabs/homebrew-tap](https://github.com/ThreeDotsLabs/homebrew-tap).

## Linux: a signed checksum file {#linux-a-signed-checksum-file}

`bento-linux-checksums.txt` lists the SHA-256 of every Linux download (the archives, `.deb`, `.rpm` and `.AppImage`), and `bento-linux-checksums.txt.sig` is its signature by the release key:

```plaintext
ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMMshCwE0b+eP5Q3wf05X7LG58rzUguFoOf+Uo9GDTgc bento release
```

The key’s source is [internal/release/key.go](https://github.com/ThreeDotsLabs/bento/blob/main/internal/release/key.go) in Bento’s repository: the app checks its own updates with it, and [the file’s history](https://github.com/ThreeDotsLabs/bento/commits/main/internal/release/key.go) shows every release that changed it. If you read this page on bento.threedots.tech, compare the key with that file. The page and the downloads come from the same server, and the repository is on GitHub. The signing itself is in [release.yml](https://github.com/ThreeDotsLabs/bento/blob/main/.github/workflows/release.yml).

The [install script](https://github.com/ThreeDotsLabs/bento/blob/main/scripts/linux/install.sh) checks the signature with that key, then the archive against its checksum, and installs nothing when either check fails. To check by hand, with OpenSSH 8.1 or newer:

```sh
echo 'release@bento ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMMshCwE0b+eP5Q3wf05X7LG58rzUguFoOf+Uo9GDTgc bento release' >allowed_signers
ssh-keygen -Y verify -f allowed_signers -I release@bento -n bento-release \
  -s bento-linux-checksums.txt.sig <bento-linux-checksums.txt
sha256sum --ignore-missing -c bento-linux-checksums.txt
```

The release workflow runs the install script on the files it is about to publish, so a release the script would refuse never goes out.

## Linux: the apt and dnf repositories {#linux-the-apt-and-dnf-repositories}

The `.deb` and the `.rpm` add Bento’s repository to apt or dnf, and the key that signs it. apt checks the signature of the repository’s index, and the index holds the SHA-256 of each package. dnf checks the signature of the index and of each `.rpm`. This GPG key is separate from the release key above. Its public half is [bento-packages.asc](https://github.com/ThreeDotsLabs/bento/blob/main/scripts/linux/bento-packages.asc), and a package puts it here:

* Debian, Ubuntu: `/usr/share/keyrings/bento.asc`
* Fedora, RHEL: `/etc/pki/rpm-gpg/RPM-GPG-KEY-bento`

To confirm an installed key matches, compare the fingerprints:

```sh
gpg --show-keys --with-fingerprint /usr/share/keyrings/bento.asc
```

The first package you install comes from outside the repository, so apt and dnf have nothing to check it against. Check it with the checksum file or the attestation.

The `PKGBUILD` for Arch repacks the release’s `.deb` and holds the SHA-256 of that file, which `makepkg` checks.

## The server for remote environments {#the-server-for-remote-environments}

The server Bento installs on a remote environment comes with a manifest signed by an Ed25519 release key. Each Bento build carries the public half of that key and checks the manifest automatically before running the server there.

## What a check doesn’t prove {#what-a-check-doesnt-prove}

A valid signature or attestation shows who built a file and from which commit. It says nothing about whether that commit is free of bugs or vulnerabilities. Release tags and commits are signed by the person who made the release, and GitHub shows them as Verified. The code under a tag is the private repository’s code at that release, published as one commit, so the public history has one commit per release.

To report a problem with a release or a key, see [SECURITY.md](/docs/reference/security-policy/).
