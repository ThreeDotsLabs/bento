package catalog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Proof int

const (
	ProofUnknown Proof = iota
	ProofNone
	ProofChecksum
	ProofSignature
)

const NoAuthorProof = "no checksum file or signature published by the author (per aqua recipe)"

func (p Proof) OnePress() bool { return p == ProofChecksum || p == ProofSignature }

func (p Proof) String() string {
	switch p {
	case ProofNone:
		return "none"
	case ProofChecksum:
		return "author's checksum"
	case ProofSignature:
		return "signature"
	}
	return "unknown"
}

const AquaCommit = "1b2fed2ab36f67db9a1c984d1562c639e619afd4"

const AquaBase = "https://raw.githubusercontent.com/aquaproj/aqua-registry"

type Recipes struct {
	Fetch  Fetcher
	Cache  Cache
	Base   string
	Commit string
}

type RecipeProof struct {
	Level       Proof
	Checks      []string
	Why         string
	URL         string
	Description string
}

var aquaPackage = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)+$`)

func (r Recipes) URL(pkg string) string {
	return r.Base + "/" + r.Commit + "/pkgs/" + pkg + "/registry.yaml"
}

func (r Recipes) Proof(ctx context.Context, pkg string) (RecipeProof, error) {
	if !aquaPackage.MatchString(pkg) || strings.Contains("/"+pkg+"/", "/../") || strings.Contains("/"+pkg+"/", "/./") {
		return RecipeProof{}, fmt.Errorf("%q isn't an aqua package name", pkg)
	}
	url := r.URL(pkg)
	key := "aqua/" + r.Commit + "/" + pkg + "/registry.yaml"
	b, ok := r.Cache.read(key)
	if !ok {
		var err error
		if b, err = r.Fetch.Fetch(ctx, url); err != nil {
			if errors.As(err, new(NotFound)) {
				return RecipeProof{}, fmt.Errorf("aqua's registry has no recipe for %s at %.7s", pkg, r.Commit)
			}
			return RecipeProof{}, fmt.Errorf("reading aqua's recipe for %s: %w", pkg, err)
		}
	}
	p, err := recipeProof(b)
	if err != nil {
		return RecipeProof{}, fmt.Errorf("reading aqua's recipe for %s: %w", pkg, err)
	}
	if !ok {
		if err := r.Cache.write(key, b); err != nil {
			return RecipeProof{}, err
		}
	}
	p.URL = url
	return p, nil
}

type toggle struct {
	Enabled        *bool  `yaml:"enabled"`
	SignerWorkflow string `yaml:"signer_workflow"`
}

func (t *toggle) on() bool { return t != nil && (t.Enabled == nil || *t.Enabled) }

type checksum struct {
	Enabled  *bool   `yaml:"enabled"`
	Type     string  `yaml:"type"`
	Asset    string  `yaml:"asset"`
	URL      string  `yaml:"url"`
	Cosign   *toggle `yaml:"cosign"`
	Minisign *toggle `yaml:"minisign"`
	Attest   *toggle `yaml:"github_artifact_attestations"`
}

func (c *checksum) on() bool {
	return c != nil && (c.Enabled == nil || *c.Enabled) && (c.Type != "" || c.Asset != "" || c.URL != "")
}

type checks struct {
	NoAsset  *bool     `yaml:"no_asset"`
	Checksum *checksum `yaml:"checksum"`
	Cosign   *toggle   `yaml:"cosign"`
	SLSA     *toggle   `yaml:"slsa_provenance"`
	Attest   *toggle   `yaml:"github_artifact_attestations"`
	Minisign *toggle   `yaml:"minisign"`
}

func (c checks) over(base checks) checks {
	if c.NoAsset == nil {
		c.NoAsset = base.NoAsset
	}
	if c.Checksum == nil {
		c.Checksum = base.Checksum
	}
	if c.Cosign == nil {
		c.Cosign = base.Cosign
	}
	if c.SLSA == nil {
		c.SLSA = base.SLSA
	}
	if c.Attest == nil {
		c.Attest = base.Attest
	}
	if c.Minisign == nil {
		c.Minisign = base.Minisign
	}
	return c
}

type platformOverride struct {
	GOOS   string `yaml:"goos"`
	GOArch string `yaml:"goarch"`
	checks `yaml:",inline"`
}

type entry struct {
	VersionConstraint string             `yaml:"version_constraint"`
	Overrides         []platformOverride `yaml:"overrides"`
	checks            `yaml:",inline"`
}

type recipe struct {
	Packages []struct {
		Description      string  `yaml:"description"`
		VersionOverrides []entry `yaml:"version_overrides"`
		entry            `yaml:",inline"`
	} `yaml:"packages"`
}

var platforms = []struct{ goos, goarch string }{{"linux", "arm64"}, {"linux", "amd64"}, {"darwin", "arm64"}}

func recipeProof(b []byte) (RecipeProof, error) {
	var r recipe
	if err := yaml.Unmarshal(b, &r); err != nil {
		return RecipeProof{}, err
	}
	if len(r.Packages) == 0 {
		return RecipeProof{}, errors.New("no package in it")
	}
	pkg := r.Packages[0]
	newest := newestEntry(pkg.entry, pkg.VersionOverrides)
	var out RecipeProof
	for i, p := range platforms {
		c := newest.checks
		for _, o := range newest.Overrides {
			if (o.GOOS == "" || o.GOOS == p.goos) && (o.GOArch == "" || o.GOArch == p.goarch) {
				c = o.checks.over(c)
				break
			}
		}
		got := proofOf(c)
		if i == 0 || got.Level < out.Level {
			out = got
		}
	}
	out.Description = pkg.Description
	return out, nil
}

func newestEntry(top entry, overrides []entry) entry {
	if top.VersionConstraint != "false" || len(overrides) == 0 {
		return top
	}
	pick := overrides[len(overrides)-1]
	for _, o := range overrides {
		if strings.TrimSpace(o.VersionConstraint) == "true" {
			pick = o
			break
		}
	}
	pick.checks = pick.checks.over(top.checks)
	if pick.Overrides == nil {
		pick.Overrides = top.Overrides
	}
	return pick
}

func proofOf(c checks) RecipeProof {
	if c.NoAsset != nil && *c.NoAsset {
		return RecipeProof{Level: ProofNone, Why: "aqua recipe has no downloadable asset for its newest releases"}
	}
	var p RecipeProof
	sign := func(t *toggle, what string) {
		if !t.on() {
			return
		}
		if t.SignerWorkflow != "" {
			what += " (" + t.SignerWorkflow + ")"
		}
		p.Checks = append(p.Checks, what)
	}
	sign(c.Cosign, "cosign signature")
	sign(c.SLSA, "SLSA provenance")
	sign(c.Attest, "GitHub attestations")
	sign(c.Minisign, "minisign signature")
	if c.Checksum.on() {
		sign(c.Checksum.Cosign, "cosign signature of the checksum file")
		sign(c.Checksum.Minisign, "minisign signature of the checksum file")
		sign(c.Checksum.Attest, "GitHub attestations of the checksum file")
	}
	if len(p.Checks) > 0 {
		p.Level = ProofSignature
	}
	if c.Checksum.on() {
		file := c.Checksum.Asset
		if file == "" {
			file = c.Checksum.URL
		}
		p.Checks = append(p.Checks, strings.TrimSpace("the author's checksum file "+file))
		if p.Level < ProofChecksum {
			p.Level = ProofChecksum
		}
	}
	if p.Level == ProofUnknown {
		p.Level = ProofNone
		p.Why = NoAuthorProof
	}
	return p
}
