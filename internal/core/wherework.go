package core

import "strings"

const (
	FactTask  FactKind = "task"
	FactPlace FactKind = "place"
)

type WorkReach struct {
	Agent, Viewer             string
	SignedIn                  bool
	Host                      string
	Repo                      string
	Untried                   string
	Remotes                   []RemoteReach
	PR                        int
	HeadRepo, HeadBranch      string
	CrossRepo, HeadPush       bool
	MaintainerEdits, BasePush bool
	CanMerge                  bool
	Rules                     string
	PRWords                   PRWords
}

type RemoteReach struct {
	Name, Repo    string
	Tried, Pushes bool
	Why           string
	Added         bool
}

func owner(repo string) string {
	o, _, _ := strings.Cut(repo, "/")
	return o
}

func (w WorkReach) yours(repo string) bool {
	return w.Viewer != "" && strings.EqualFold(owner(repo), w.Viewer)
}

func (w WorkReach) remoteFor(repo string) (RemoteReach, bool) {
	var found RemoteReach
	ok := false
	for _, r := range w.Remotes {
		if !strings.EqualFold(r.Repo, repo) {
			continue
		}
		if !ok || r.Pushes && !found.Pushes {
			found, ok = r, true
		}
	}
	return found, ok
}

func (w WorkReach) fork() string {
	for _, r := range w.Remotes {
		if r.Pushes && w.yours(r.Repo) && !strings.EqualFold(r.Repo, w.Repo) {
			return r.Repo
		}
	}
	return ""
}

func (w WorkReach) headReachable() bool {
	if !w.CrossRepo {
		return w.BasePush
	}
	return w.HeadPush || w.MaintainerEdits && w.BasePush
}

func WhereWorkGoes(w WorkReach) []RowFact {
	agent := w.Agent
	if agent == "" {
		agent = string(AgentClaude)
	}
	task, ok := w.task(agent)
	out := []RowFact{task}
	out = append(out, w.places(ok)...)
	return out
}

func (w WorkReach) task(agent string) (RowFact, bool) {
	f := RowFact{Kind: FactTask}
	pr, short, aShort := w.PRWords.Ref(w.PR), w.PRWords.Short(), w.PRWords.AShort()
	switch {
	case w.Host != "":
		f.Text, f.Warn = w.Host+" isn't supported yet: "+agent+" can commit and push there, with no pull request.", true
		return f, false
	case !w.SignedIn:
		f.Text, f.Warn = "Not signed in to "+w.PRWords.SiteName()+": bento can't tell where "+agent+" could push.", true
		if w.PRWords.SiteName() == GitHubPRWords.Site {
			f.Offer = OfferSignIn
		}
		return f, false
	case w.PR > 0 && w.headReachable():
		switch {
		case !w.CrossRepo:
			f.Text = "A push can update " + pr + ": its branch " + w.HeadBranch + " is on " + w.Repo + ", where you can push."
		case w.HeadPush && w.yours(w.HeadRepo):
			f.Text = "A push can update " + pr + ": its branch is on your fork, " + w.HeadRepo + "."
		case w.HeadPush:
			f.Text = "A push can update " + pr + ": you can push to its branch on " + w.HeadRepo + "."
		default:
			f.Text = "A push can update " + pr + ": " + owner(w.HeadRepo) + " allows edits by maintainers on " + w.HeadRepo + "."
		}
		return f, true
	case w.PR > 0:
		why := "you can't push to " + w.HeadRepo
		if w.BasePush && !w.MaintainerEdits {
			why = w.HeadRepo + " doesn't allow edits by maintainers"
		}
		instead := agent + " can push to a fork of yours and open " + aShort + " into theirs."
		if fork := w.fork(); fork != "" {
			instead = agent + " can push to your fork, " + fork + ", and open " + aShort + " into theirs."
		}
		f.Text, f.Warn = "No push can update "+pr+": "+why+"; "+instead, true
		return f, false
	}
	rules := ""
	if w.Rules != "" {
		rules = " (" + w.Rules + ")"
	}
	base, baseOK := w.remoteFor(w.Repo)
	switch {
	case baseOK && base.Pushes && w.CanMerge:
		f.Text = agent + " can push a new branch to " + w.Repo + ", open the " + short + " and merge it" + rules + "."
	case baseOK && base.Pushes:
		f.Text = agent + " can push a new branch to " + w.Repo + " and open the " + short + "; its maintainers merge it."
	case w.fork() != "":
		f.Text = agent + " can push a new branch to your fork, " + w.fork() + ", and open " + aShort + " into " + w.Repo + "."
	case w.Untried != "" && w.BasePush && w.CanMerge:
		f.Text = agent + " could push a new branch to " + w.Repo + ", open the " + short + " and merge it" + rules + ": a push is tried " + w.Untried + "."
	case w.Untried != "" && w.BasePush:
		f.Text = agent + " could push a new branch to " + w.Repo + " and open the " + short + ": a push is tried " + w.Untried + "."
	case w.Untried != "":
		f.Text = "bento tries where " + agent + " could push " + w.Untried + "."
		return f, true
	default:
		why := "no remote of the checkout takes a push"
		for _, r := range w.Remotes {
			if r.Tried && !r.Pushes {
				why = r.Name + " refused it: " + r.Why
				break
			}
		}
		f.Text, f.Warn = "No push from here can reach "+w.PRWords.SiteName()+": "+why+". "+agent+" can still commit here.", true
		return f, false
	}
	return f, true
}

func (w WorkReach) places(ok bool) []RowFact {
	var out []RowFact
	headDone := false
	if w.PR > 0 && w.CrossRepo && w.HeadRepo != "" {
		f := RowFact{Kind: FactPlace, Place: w.HeadRepo + ":" + w.HeadBranch, Text: "updates " + w.PRWords.Ref(w.PR)}
		r, named := w.remoteFor(w.HeadRepo)
		if named {
			f.Place = r.Name + "/" + w.HeadBranch
		}
		if w.yours(w.HeadRepo) {
			f.Text += " · your fork"
		}
		if named && r.Added {
			f.Text += ", after Add Remote above"
		}
		if !w.headReachable() {
			f.Text = "would update " + w.PRWords.Ref(w.PR) + ", but " + w.headWhy()
			f.Warn = !ok
			f.No = ok
		}
		out = append(out, f)
		headDone = true
	}
	for _, r := range w.Remotes {
		if headDone && strings.EqualFold(r.Repo, w.HeadRepo) && r.Pushes {
			continue
		}
		f := RowFact{Kind: FactPlace, Place: r.Name + " (" + r.Repo + ")"}
		switch {
		case !r.Tried:
			f.Text, f.No = "a push is tried "+orStr(w.Untried, "once it is added"), true
		case r.Pushes && !w.SignedIn:
			f.Text = "a push goes through"
		case r.Pushes && strings.EqualFold(r.Repo, w.Repo):
			f.Text = "a new branch there"
			if w.PR == 0 && w.CanMerge {
				f.Text += " · the " + w.PRWords.Short() + " and the merge there"
			} else if w.PR == 0 {
				f.Text += " · " + w.PRWords.AShort() + " there"
			}
		case r.Pushes && w.yours(r.Repo):
			f.Text = "a new branch on your fork · " + w.PRWords.AShort() + " into " + w.Repo
		case r.Pushes:
			f.Text = "a new branch there"
		case strings.Contains(r.Why, "no write access"):
			f.Text = "read only for you: no push, no merge there"
			f.Warn, f.No = !ok, ok
		default:
			f.Text = r.Why
			f.Warn, f.No = !ok, ok
		}
		if r.Added {
			f.Text += ", after Add Remote above"
		}
		out = append(out, f)
	}
	return out
}

func (w WorkReach) headWhy() string {
	if w.BasePush && !w.MaintainerEdits {
		return "its author doesn't allow edits by maintainers"
	}
	return "you have no write access there"
}

func orStr(s, or string) string {
	if s != "" {
		return s
	}
	return or
}

func WorkFactsText(facts []RowFact) string {
	var lines []string
	for _, f := range facts {
		switch {
		case f.Kind == FactTask && f.Offer == OfferSignIn:
		case f.Kind == FactTask, f.Kind == FactLinkedPR:
			lines = append(lines, "- "+f.Text)
		case f.Kind == FactPlace:
			lines = append(lines, "- "+f.Place+": "+f.Text)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "Where your work can go, as bento checked it when your work started:\n" + strings.Join(lines, "\n") + "\nWhen you are done, put your work on your card: stage commit, push and open_pr as the facts above allow, then call request_approval. Proposing is not committing: nothing on your card runs before the user approves it."
}
