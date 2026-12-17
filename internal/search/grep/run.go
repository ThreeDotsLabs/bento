package grep

type Run struct {
	Matches []Match
	Stats   Stats
	Running bool
	Err     string
	Notes   []Note
}

type Note struct {
	Worktree         string
	Name             string
	Waiting          bool
	Failed           string
	Missing, Ignored []string
	TooLarge         int
	LinksOut         int
}

func (n Note) Quiet() bool {
	return !n.Waiting && n.Failed == "" && len(n.Missing) == 0 && len(n.Ignored) == 0 && n.TooLarge == 0 && n.LinksOut == 0
}
