package provenance

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"strings"
)

type Lookup struct {
	Get    Getter
	Hop    Hopper
	Verify Verifier
}

type ReleaseFile struct {
	Owner, Repo, Tag, Asset string
}

type NPMFile struct {
	Package, Version, Path string
}

func (l Lookup) GitHubReleaseAsset(ctx context.Context, rf ReleaseFile, file *Content) (Source, error) {
	s := Source{Kind: KindGitHubRelease}
	if err := l.github(ctx, &s, rf); err != nil {
		return Source{}, err
	}
	if err := addFile(&s, file); err != nil {
		return Source{}, err
	}
	if err := l.attestations(ctx, &s, rf); err != nil {
		return Source{}, err
	}
	if err := l.finish(ctx, &s, rf); err != nil {
		return Source{}, err
	}
	return s, nil
}

func (l Lookup) NPMBacked(ctx context.Context, rf ReleaseFile, nf NPMFile, file *Content) (Source, error) {
	s := Source{Kind: KindNPMBacked}
	if err := l.github(ctx, &s, rf); err != nil {
		return Source{}, err
	}
	if err := addFile(&s, file); err != nil {
		return Source{}, err
	}
	if err := l.attestations(ctx, &s, rf); err != nil {
		return Source{}, err
	}
	if err := l.npm(ctx, &s, nf); err != nil {
		return Source{}, err
	}
	if err := l.finish(ctx, &s, rf); err != nil {
		return Source{}, err
	}
	return s, nil
}

func (l Lookup) Address(ctx context.Context, raw string, file *Content) (Source, error) {
	if rf, ok := releaseDownload(raw); ok {
		return l.GitHubReleaseAsset(ctx, rf, file)
	}
	s := Source{Kind: KindAddress}
	d, err := FollowRedirects(ctx, l.Hop, raw)
	if err != nil {
		return Source{}, err
	}
	s.Download = &d
	if ba, ok := readBranchAddress(raw); ok {
		p, err := pin(ctx, l.Get, ba)
		if err != nil {
			return Source{}, err
		}
		s.Pin = &p
	}
	if o, r, ok := githubRepoOf(raw); ok {
		ow, err := owner(ctx, l.Get, o)
		if err != nil {
			return Source{}, err
		}
		rp, err := repo(ctx, l.Get, o, r)
		if err != nil {
			return Source{}, err
		}
		s.Owner, s.Repo = &ow, &rp
	}
	if err := addFile(&s, file); err != nil {
		return Source{}, err
	}
	host := hostOf(raw)
	s.Proofs = append(s.Proofs, newProof(ProofNone, false,
		"Only your hash: nothing at "+host+" says what this file should be"))
	s.Warnings = append(s.Warnings, Warning{Kind: WarnNoProvenance,
		Words: host + " publishes no provenance, so the build commit and workflow can't be verified"})
	scriptWarning(&s)
	settle(&s)
	return s, nil
}

func (l Lookup) github(ctx context.Context, s *Source, rf ReleaseFile) error {
	ow, err := owner(ctx, l.Get, rf.Owner)
	if err != nil {
		return err
	}
	rp, err := repo(ctx, l.Get, rf.Owner, rf.Repo)
	if err != nil {
		return err
	}
	rel, err := release(ctx, l.Get, rf.Owner, rf.Repo, rf.Tag)
	if err != nil {
		return err
	}
	s.Owner, s.Repo, s.Release = &ow, &rp, &rel
	for i := range rel.Assets {
		if rel.Assets[i].Name == rf.Asset {
			s.Asset = &rel.Assets[i]
		}
	}
	if s.Asset == nil {
		return fmt.Errorf("release %s of %s/%s has no file %s", rf.Tag, rf.Owner, rf.Repo, rf.Asset)
	}
	d, err := FollowRedirects(ctx, l.Hop, s.Asset.URL)
	if err != nil {
		return err
	}
	s.Download = &d
	if s.Asset.Digest != "" {
		s.Proofs = append(s.Proofs, newProof(ProofGitHubDigest, false,
			fmt.Sprintf("%s: the file uploaded by %s is sha256 %s", Says(ProofGitHubDigest, false), s.Asset.Uploader, s.Asset.Digest)))
		agree(s, Agreement{Kind: ProofGitHubDigest, Who: "GitHub's digest", Value: s.Asset.Digest})
	}
	return l.checksumFile(ctx, s, rf)
}

func (l Lookup) checksumFile(ctx context.Context, s *Source, rf ReleaseFile) error {
	for _, a := range s.Release.Assets {
		if !isChecksumFile(a.Name, rf.Asset) {
			continue
		}
		d, err := FollowRedirects(ctx, l.Hop, a.URL)
		if err != nil {
			return err
		}
		b, err := l.Get.Get(ctx, d.Final)
		if err != nil {
			return fmt.Errorf("reading %s of %s/%s %s: %w", a.Name, rf.Owner, rf.Repo, rf.Tag, err)
		}
		sum, ok := checksumFor(b, rf.Asset, !strings.Contains(strings.ToLower(a.Name), "sums"))
		if !ok {
			continue
		}
		s.Proofs = append(s.Proofs, newProof(ProofChecksumFile, false,
			fmt.Sprintf("The author's %s lists %s as sha256 %s", a.Name, rf.Asset, sum)))
		agree(s, Agreement{Kind: ProofChecksumFile, Who: "the author's " + a.Name, Value: sum})
		return nil
	}
	return nil
}

func isChecksumFile(name, asset string) bool {
	n := strings.ToLower(name)
	if n == strings.ToLower(asset)+".sha256" || n == strings.ToLower(asset)+".sha256sum" {
		return true
	}
	return strings.Contains(n, "checksums") || strings.Contains(n, "sha256sums")
}

func checksumFor(b []byte, name string, own bool) (string, bool) {
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 || !isSHA256(fields[0]) {
			continue
		}
		if len(fields) == 1 && own || len(fields) > 1 && path.Base(strings.TrimPrefix(fields[1], "*")) == name {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
}

func isSHA256(s string) bool {
	_, err := hex.DecodeString(s)
	return len(s) == 64 && err == nil
}

func (l Lookup) attestations(ctx context.Context, s *Source, rf ReleaseFile) error {
	sum := s.Asset.Digest
	if sum == "" {
		sum = s.Hash.SHA256
	}
	if sum == "" {
		return nil
	}
	bundles, err := attestationBundles(ctx, l.Get, rf.Owner, rf.Repo, sum)
	if err != nil {
		return err
	}
	digest, _ := hex.DecodeString(sum)
	for _, b := range bundles {
		st, err := readStatement(b)
		if err != nil {
			return fmt.Errorf("a GitHub attestation of %s/%s: %w", rf.Owner, rf.Repo, err)
		}
		if !st.names("sha256", sum) {
			continue
		}
		switch st.PredicateType {
		case predicateSLSA:
			build, err := st.slsaBuild(ProofGitHubAttestation)
			if err != nil {
				return fmt.Errorf("a GitHub attestation of %s/%s: %w", rf.Owner, rf.Repo, err)
			}
			ok, why, err := verify(ctx, l.Verify, b, Digest{Algorithm: "sha256", Value: digest},
				Identity{Repository: build.Repository, Workflow: build.Workflow})
			if err != nil {
				return err
			}
			build.Verified, build.Says, build.NotChecked = ok, Says(ProofGitHubAttestation, ok), why
			s.Proofs = append(s.Proofs, newProof(ProofGitHubAttestation, ok, buildWords(build)))
			if s.Build == nil {
				s.Build = &build
			}
		case predicateRelease:
			says := Says(ProofGitHubRelease, false)
			if l.Verify != nil {
				says += " (not checked by bento: signed with GitHub's own Sigstore, which bento has no root for)"
			}
			s.Proofs = append(s.Proofs, newProof(ProofGitHubRelease, false,
				fmt.Sprintf("%s: release %s of %s/%s is immutable and holds this file", says, rf.Tag, rf.Owner, rf.Repo)))
		}
	}
	return nil
}

func (l Lookup) npm(ctx context.Context, s *Source, nf NPMFile) error {
	integrity, err := npmIntegrity(ctx, l.Get, nf.Package, nf.Version)
	if err != nil {
		return err
	}
	pkg := NPMPackage{Name: nf.Package, Version: nf.Version, Integrity: integrity, Path: nf.Path}
	bundle, err := npmSLSABundle(ctx, l.Get, nf.Package, nf.Version)
	if err != nil {
		return err
	}
	if bundle != nil {
		st, err := readStatement(bundle)
		if err != nil {
			return fmt.Errorf("npm's provenance of %s@%s: %w", nf.Package, nf.Version, err)
		}
		_, tarball, err := sriHex(integrity)
		if err != nil {
			return err
		}
		pkg.SignedSubject = st.names("sha512", tarball)
		build, err := st.slsaBuild(ProofNPMProvenance)
		if err != nil {
			return fmt.Errorf("npm's provenance of %s@%s: %w", nf.Package, nf.Version, err)
		}
		raw, _ := hex.DecodeString(tarball)
		ok, why, err := verify(ctx, l.Verify, bundle, Digest{Algorithm: "sha512", Value: raw},
			Identity{Repository: build.Repository, Workflow: build.Workflow})
		if err != nil {
			return err
		}
		build.Verified, build.Says, build.NotChecked = ok, Says(ProofNPMProvenance, ok), why
		if pkg.SignedSubject {
			s.Proofs = append(s.Proofs, newProof(ProofNPMProvenance, ok, buildWords(build)))
			if s.Build == nil || !s.Build.Verified && ok {
				s.Build = &build
			}
		} else {
			s.Warnings = append(s.Warnings, Warning{Kind: WarnHashDisagrees,
				Words: fmt.Sprintf("npm provenance for %s@%s refers to a different tarball than the one served", nf.Package, nf.Version)})
		}
	}
	files, err := npmFileIntegrity(ctx, l.Get, nf.Package, nf.Version)
	if err != nil {
		return err
	}
	fi, ok := files[strings.TrimPrefix(nf.Path, "package/")]
	if !ok {
		return fmt.Errorf("%s@%s has no file %s", nf.Package, nf.Version, nf.Path)
	}
	pkg.FileIntegrity = fi
	alg, sum, err := sriHex(fi)
	if err != nil {
		return err
	}
	if alg != "sha256" {
		return fmt.Errorf("%s in %s@%s has a %s integrity, not sha256", nf.Path, nf.Package, nf.Version, alg)
	}
	s.NPM = &pkg
	agree(s, Agreement{Kind: ProofNPMFile, Who: "the file inside the npm package " + nf.Package + "@" + nf.Version, Value: sum})
	return nil
}

func (l Lookup) finish(ctx context.Context, s *Source, rf ReleaseFile) error {
	if s.Build != nil {
		c, err := commit(ctx, l.Get, rf.Owner, rf.Repo, s.Build.Commit)
		if err != nil {
			return err
		}
		s.Build.CommitAuthor, s.Build.CommitTitle, s.Build.CommitDate, s.Build.CommitSigned = c.Author, c.Title, c.Date, c.Signed
		tc, err := tagCommit(ctx, l.Get, rf.Owner, rf.Repo, rf.Tag)
		if err != nil {
			return err
		}
		t := TagCommit{Tag: rf.Tag, TagCommit: tc, BuildCommit: s.Build.Commit}
		if !t.Same() {
			t.After, t.Before, err = apart(ctx, l.Get, rf.Owner, rf.Repo, t.BuildCommit, t.TagCommit)
			if err != nil {
				return err
			}
			s.Warnings = append(s.Warnings, Warning{Kind: WarnTagElsewhere, Words: tagWords(t)})
		}
		s.Tag = &t
	} else {
		s.Warnings = append(s.Warnings, Warning{Kind: WarnNoProvenance,
			Words: rf.Owner + " publishes no provenance, so the build commit and workflow for " + rf.Asset + " can't be verified"})
	}
	if !s.Release.Immutable {
		s.Warnings = append(s.Warnings, Warning{Kind: WarnNotImmutable,
			Words: "Release isn't immutable: the author can replace files under " + rf.Tag + " (your frozen hash will catch any change)"})
	}
	scriptWarning(s)
	settle(s)
	return nil
}

func tagWords(t TagCommit) string {
	var where string
	switch {
	case t.Before == 0:
		where = fmt.Sprintf("%d %s after", t.After, commits(t.After))
	case t.After == 0:
		where = fmt.Sprintf("%d %s before", t.Before, commits(t.Before))
	default:
		where = fmt.Sprintf("on another line, %d %s after and %d before", t.After, commits(t.After), t.Before)
	}
	return fmt.Sprintf("Tag %s points to %s (%s build commit %s), so the tag has different code. Read the Source opens %s.",
		t.Tag, short(t.TagCommit), where, short(t.BuildCommit), short(t.BuildCommit))
}

func commits(n int) string {
	if n == 1 {
		return "commit"
	}
	return "commits"
}

func buildWords(b Build) string {
	return fmt.Sprintf("%s: built by %s in %s at %s (%s), %s",
		b.SaysWhy(), b.Workflow, strings.TrimPrefix(b.Repository, "https://github.com/"), short(b.Commit), b.Ref, b.RunURL)
}

func (b Build) SaysWhy() string {
	if b.NotChecked == "" {
		return b.Says
	}
	return b.Says + " (not checked by bento: " + b.NotChecked + ")"
}

func scriptWarning(s *Source) {
	if s.File == nil || s.File.Script == nil || len(s.File.Script.Fetches) == 0 {
		return
	}
	n := len(s.File.Script.Fetches)
	s.Warnings = append(s.Warnings, Warning{Kind: WarnScriptFetches,
		Words: fmt.Sprintf("Downloads from %d %s at runtime (not covered by the frozen hash)", n, places(n))})
}

func places(n int) string {
	if n == 1 {
		return "place"
	}
	return "places"
}

func addFile(s *Source, c *Content) error {
	if c == nil {
		return nil
	}
	f, err := ReadFile(*c)
	if err != nil {
		return err
	}
	s.File = &f
	s.Hash.SHA256, s.Hash.OfFile = f.SHA256, true
	return nil
}

func agree(s *Source, a Agreement) {
	a.Value = strings.ToLower(a.Value)
	s.Hash.Agrees = append(s.Hash.Agrees, a)
}

func settle(s *Source) {
	if !s.Hash.OfFile && s.Hash.SHA256 == "" && len(s.Hash.Agrees) > 0 {
		s.Hash.SHA256 = s.Hash.Agrees[0].Value
	}
	for i := range s.Hash.Agrees {
		a := &s.Hash.Agrees[i]
		a.Matches = a.Value == s.Hash.SHA256
		if !a.Matches {
			s.Warnings = append(s.Warnings, Warning{Kind: WarnHashDisagrees,
				Words: fmt.Sprintf("%s says sha256 %s; the file is %s", a.Who, short(a.Value), short(s.Hash.SHA256))})
		}
	}
}

func releaseDownload(raw string) (ReleaseFile, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "github.com" {
		return ReleaseFile{}, false
	}
	p := strings.Split(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
	if len(p) != 6 || p[2] != "releases" || p[3] != "download" {
		return ReleaseFile{}, false
	}
	tag, err1 := url.PathUnescape(p[4])
	asset, err2 := url.PathUnescape(p[5])
	if err1 != nil || err2 != nil {
		return ReleaseFile{}, false
	}
	return ReleaseFile{Owner: p[0], Repo: p[1], Tag: tag, Asset: asset}, true
}

func githubRepoOf(raw string) (o, r string, ok bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", false
	}
	p := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	switch u.Hostname() {
	case "github.com", "raw.githubusercontent.com":
		if len(p) >= 3 && p[0] != "" && p[1] != "" {
			return p[0], p[1], true
		}
	}
	return "", "", false
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.Hostname()
}
