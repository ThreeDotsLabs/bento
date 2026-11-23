package forge

type PRFile struct {
	Path, Previous       string
	Status               string
	Additions, Deletions int
	Patch                string
}
