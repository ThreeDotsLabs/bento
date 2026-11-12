package provenance

import (
	"fmt"
	"strings"
	"time"
)

type DebianPackage struct {
	Name, Version, Arch string
	Maintainer          string
	Suite               string
	Filename            string
	Size                int64
	SHA256              string
	Snapshot            time.Time
	IndexChecked        bool
}

func (p DebianPackage) URL() string {
	archive := "debian"
	if strings.HasSuffix(p.Suite, "-security") {
		archive = "debian-security"
	}
	return "https://snapshot.debian.org/archive/" + archive + "/" + p.Snapshot.UTC().Format("20060102T150405Z") + "/" + p.Filename
}

func Debian(p DebianPackage, file *Content) (Source, error) {
	s := Source{Kind: KindDebian, Debian: &p, Download: &Download{URL: p.URL(), Final: p.URL()}}
	s.Proofs = append(s.Proofs, newProof(ProofDebianIndex, p.IndexChecked,
		fmt.Sprintf("%s: %s %s from %s, %d bytes, sha256 %s", Says(ProofDebianIndex, p.IndexChecked), p.Name, p.Version, p.Suite, p.Size, p.SHA256)))
	if err := addFile(&s, file); err != nil {
		return Source{}, err
	}
	agree(&s, Agreement{Kind: ProofDebianIndex, Who: "Debian's signed index", Value: p.SHA256, Verified: p.IndexChecked})
	settle(&s)
	return s, nil
}
