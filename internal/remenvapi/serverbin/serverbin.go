package serverbin

import (
	"crypto/ed25519"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

//go:embed bin
var embedded embed.FS

var ReleaseKey = ""

var ErrMissing = errors.New("this build of bento has no server for remote environments: build it with `make server` (make run and make install do)")

type Manifest struct {
	Revision      uint64           `json:"revision"`
	Version       string           `json:"version,omitempty"`
	ServerVersion string           `json:"serverVersion,omitempty"`
	Files         map[string]Entry `json:"files"`
}

type Entry struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type Build struct {
	Revision      uint64
	Platform      string
	Program       []byte
	SHA256        string
	Signed        bool
	Version       string
	ServerVersion semver.Version
}

func Carried(arch string) (Build, error) {
	return carried(embedded, ReleaseKey, arch)
}

func carried(fsys fs.FS, key, arch string) (Build, error) {
	platform := "linux/" + arch
	man, err := fs.ReadFile(fsys, "bin/manifest.json")
	if err != nil {
		return Build{}, ErrMissing
	}
	var m Manifest
	if err := json.Unmarshal(man, &m); err != nil {
		return Build{}, fmt.Errorf("the server's manifest doesn't read: %w", err)
	}
	signed := false
	if key != "" {
		pub, err := base64.StdEncoding.DecodeString(key)
		if err != nil || len(pub) != ed25519.PublicKeySize {
			return Build{}, errors.New("this bento's release key doesn't read: it sends no server")
		}
		sig, err := fs.ReadFile(fsys, "bin/manifest.sig")
		if err != nil || !ed25519.Verify(pub, man, sig) {
			return Build{}, fmt.Errorf("bento refused its server revision %d: its signature didn't check, so nothing is sent", m.Revision)
		}
		signed = true
	}
	e, ok := m.Files[platform]
	if !ok {
		return Build{}, fmt.Errorf("this bento carries no server for %s", platform)
	}
	prog, err := fs.ReadFile(fsys, "bin/"+e.Name)
	if err != nil {
		return Build{}, ErrMissing
	}
	h := sha256.Sum256(prog)
	got := hex.EncodeToString(h[:])
	if got != e.SHA256 || int64(len(prog)) != e.Size {
		return Build{}, fmt.Errorf("bento refused its server revision %d for %s: its sum is not the manifest's, so nothing is sent", m.Revision, platform)
	}
	sv := semver.Revision(m.Revision)
	if m.ServerVersion != "" {
		if sv, err = semver.Parse(m.ServerVersion); err != nil {
			return Build{}, fmt.Errorf("the server's manifest doesn't read: %w", err)
		}
	}
	return Build{Revision: m.Revision, Platform: platform, Program: prog, SHA256: got, Signed: signed, Version: m.Version, ServerVersion: sv}, nil
}
