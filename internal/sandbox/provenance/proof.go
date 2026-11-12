package provenance

import (
	"context"
	"errors"
	"fmt"
)

type Proof struct {
	Kind     ProofKind
	Level    Level
	Verified bool
	Words    string
}

type ProofKind int

const (
	ProofNPMProvenance ProofKind = iota
	ProofGitHubAttestation
	ProofGitHubRelease
	ProofChecksumFile
	ProofGitHubDigest
	ProofNPMFile
	ProofDebianIndex
	ProofNone
)

type Level int

const (
	LevelYours Level = iota
	LevelHost
	LevelAuthor
	LevelSigned
)

var proofKinds = map[ProofKind]struct {
	level  Level
	issuer string
}{
	ProofNPMProvenance:     {LevelSigned, "npm"},
	ProofGitHubAttestation: {LevelSigned, "GitHub"},
	ProofGitHubRelease:     {LevelSigned, "GitHub"},
	ProofChecksumFile:      {LevelAuthor, "the author's checksum file"},
	ProofGitHubDigest:      {LevelHost, "GitHub"},
	ProofNPMFile:           {LevelSigned, "unpkg"},
	ProofDebianIndex:       {LevelSigned, "Debian's index"},
	ProofNone:              {LevelYours, "you"},
}

func Says(k ProofKind, verified bool) string {
	if verified {
		return "Checked by bento"
	}
	return proofKinds[k].issuer + " says"
}

func newProof(k ProofKind, verified bool, words string) Proof {
	return Proof{Kind: k, Level: proofKinds[k].level, Verified: verified, Words: words}
}

func (s Source) Best() Level {
	best := LevelYours
	for _, p := range s.Proofs {
		if p.Level > best {
			best = p.Level
		}
	}
	return best
}

type Verifier interface {
	Verify(ctx context.Context, bundle []byte, digest Digest, want Identity) error
}

type NotChecked struct {
	Why string
}

func (n NotChecked) Error() string { return "not checked by bento: " + n.Why }

type Digest struct {
	Algorithm string
	Value     []byte
}

type Identity struct {
	Repository string
	Workflow   string
}

func verify(ctx context.Context, v Verifier, bundle []byte, d Digest, id Identity) (ok bool, notChecked string, err error) {
	if v == nil {
		return false, "", nil
	}
	err = v.Verify(ctx, bundle, d, id)
	var nc NotChecked
	if errors.As(err, &nc) {
		return false, nc.Why, nil
	}
	if err != nil {
		return false, "", fmt.Errorf("the signature over %s's build of %s doesn't check: %w", id.Repository, id.Workflow, err)
	}
	return true, "", nil
}
