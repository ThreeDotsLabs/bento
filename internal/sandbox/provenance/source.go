package provenance

import "time"

type Source struct {
	Kind SourceKind

	Owner   *Owner
	Repo    *Repo
	Release *Release
	Asset   *Asset
	Build   *Build
	Tag     *TagCommit
	NPM     *NPMPackage

	Download *Download
	Pin      *Pin

	File *File
	Hash Hash

	Debian *DebianPackage

	Proofs   []Proof
	Warnings []Warning
}

type SourceKind int

const (
	KindGitHubRelease SourceKind = iota
	KindAddress
	KindNPMBacked
	KindDebian
)

type Owner struct {
	Login        string
	Name         string
	Organization bool
	Verified     bool
	Domain       string
	Since        time.Time
	URL          string
}

type Repo struct {
	FullName string
	URL      string
	License  string
	Stars    int
	Since    time.Time
}

type Release struct {
	Tag        string
	URL        string
	Published  time.Time
	Author     string
	Immutable  bool
	Prerelease bool
	Assets     []Asset
}

type Asset struct {
	Name     string
	Size     int64
	Digest   string
	Uploader string
	URL      string
}

type Build struct {
	From         ProofKind
	Repository   string
	Workflow     string
	Ref          string
	Commit       string
	RunURL       string
	Builder      string
	CommitAuthor string
	CommitTitle  string
	CommitDate   time.Time
	CommitSigned bool
	Verified     bool
	Says         string
	NotChecked   string
}

type TagCommit struct {
	Tag           string
	TagCommit     string
	BuildCommit   string
	After, Before int
}

func (t TagCommit) Same() bool { return t.TagCommit == t.BuildCommit }

type NPMPackage struct {
	Name, Version string
	Integrity     string
	SignedSubject bool
	Path          string
	FileIntegrity string
}

type Download struct {
	URL   string
	Hops  []Hop
	Final string
}

type Hop struct {
	From, To string
	Status   int
}

type Pin struct {
	Owner, Repo, Branch string
	Commit              string
	URL                 string
}

type File struct {
	Name        string
	Size        int64
	SHA256      string
	Type        FileType
	Arch        string
	Linking     string
	Interpreter string
	Format      string
	Script      *Script
}

type FileType int

const (
	FileOther FileType = iota
	FileELF
	FileMachO
	FileScript
	FileArchive
)

type Hash struct {
	SHA256 string
	OfFile bool
	Agrees []Agreement
}

type Agreement struct {
	Kind     ProofKind
	Who      string
	Value    string
	Matches  bool
	Verified bool
}

type Warning struct {
	Kind  WarningKind
	Words string
}

type WarningKind int

const (
	WarnTagElsewhere WarningKind = iota
	WarnNotImmutable
	WarnNoProvenance
	WarnHashDisagrees
	WarnScriptFetches
)
