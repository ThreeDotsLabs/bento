package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type remEnvPlace struct {
	sp    core.Space
	repo  forge.Repo
	words forge.Words
}

func (p remEnvPlace) outside() bool { return p.sp.ID == "" }

func (p remEnvPlace) put(params map[string]string) {
	if p.outside() {
		params[core.ParamRepo] = repoRef(p.repo)
	} else {
		params["space"] = string(p.sp.ID)
	}
	putRepoForge(params, p.repo, p.words)
}

func (p remEnvPlace) name() string {
	if p.outside() {
		return p.repo.String() + " on " + p.words.Site
	}
	return p.sp.Name
}

func (p remEnvPlace) detail(repo forge.Repo) string {
	if p.outside() {
		return p.name()
	}
	return repo.String() + " · " + p.sp.Name
}

func (a *App) remEnvPlaceOf(sc toolScope, space, repo string) (remEnvPlace, error) {
	space, repo = strings.TrimSpace(space), strings.TrimSpace(repo)
	switch {
	case space != "" && repo != "":
		return remEnvPlace{}, errors.New("pass space or repo, not both")
	case space == "" && repo == "":
		return remEnvPlace{}, errors.New("space is required, or repo: a repository's link (owner/name on GitHub) outside your spaces")
	case space != "":
		sp, err := a.findSpace(sc, space)
		if err != nil {
			return remEnvPlace{}, err
		}
		return a.spacePlace(sp), nil
	}
	l, err := a.parseLink(repo)
	if err == nil && !l.Repo.Kind.Known() && l.Repo.Host != "" {
		a.probeHost(l.Repo.Host)
	}
	if err != nil {
		return remEnvPlace{}, err
	}
	if l.Repo.Name == "" {
		return remEnvPlace{}, fmt.Errorf("repo is a repository's link or owner/name, not %q", repo)
	}
	if !a.forgeFor(l.Repo).Supported() {
		return remEnvPlace{}, fmt.Errorf("bento doesn't reach %s yet", l.Repo.Host)
	}
	if sp, ok := a.spaceOfRepo(sc, l.Repo); ok {
		switch {
		case sc.sees(sp.ID):
			return a.spacePlace(sp), nil
		case sc.knows(sp.ID):
			return remEnvPlace{}, cantSee(sp)
		}
		return remEnvPlace{}, fmt.Errorf("no space has %s (see list_spaces)", l.Repo.String())
	}
	return remEnvPlace{repo: l.Repo, words: a.repoWords(l.Repo)}, nil
}

func (a *App) spaceOfRepo(sc toolScope, repo forge.Repo) (core.Space, bool) {
	a.pulls.mu.Lock()
	var ids []core.ID
	for sid, s := range a.pulls.bySpace {
		r := s.list.Repo
		if r.Name != "" && strings.EqualFold(r.Host, repo.Host) && strings.EqualFold(r.String(), repo.String()) {
			ids = append(ids, sid)
		}
	}
	a.pulls.mu.Unlock()
	if len(ids) == 0 {
		return core.Space{}, false
	}
	rank := func(id core.ID) int {
		switch {
		case sc.space != "" && id == sc.space:
			return 0
		case sc.sees(id):
			return 1
		case sc.knows(id):
			return 2
		}
		return 3
	}
	slices.SortFunc(ids, func(x, y core.ID) int {
		if c := rank(x) - rank(y); c != 0 {
			return c
		}
		return strings.Compare(string(x), string(y))
	})
	return a.State.Space(ids[0])
}

func (a *App) signedInOutside(ctx context.Context, repo forge.Repo) error {
	f := a.forgeFor(repo)
	if f.Token() != "" {
		return nil
	}
	if f.isOther() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		for !a.HostAuth(repo.Host).Checked {
			select {
			case <-ctx.Done():
				return fmt.Errorf("bento is still asking %s who is signed in: try again in a moment", repo.Host)
			case <-time.After(50 * time.Millisecond):
			}
			f.Token()
		}
		if f.Token() != "" {
			return nil
		}
	}
	why := f.NotSignedIn()
	if f.isOther() {
		return errors.New(why + ": the user signs in in Settings › GitLab")
	}
	return errors.New(why + ": the user signs in with " + core.GitHubSignInLabel + " in the Pull Requests panel")
}

func (a *App) spacePlace(sp core.Space) remEnvPlace {
	a.pulls.mu.Lock()
	repo := a.pulls.space(sp.ID).list.Repo
	a.pulls.mu.Unlock()
	return remEnvPlace{sp: sp, repo: repo, words: a.spaceWords(sp.ID)}
}

func (a *App) readOutside(ctx context.Context, seen *gitToolSeen, n int) error {
	repo := seen.remEnv.repo
	if err := a.signedInOutside(ctx, repo); err != nil {
		return err
	}
	if n <= 0 {
		return nil
	}
	c, err := a.repoAPI(repo)
	if err != nil {
		return err
	}
	d, err := c.PRDetail(ctx, repo, n)
	if err != nil {
		w := seen.remEnv.words
		return fmt.Errorf("%s can't read %s of %s: %w", w.Site, w.Ref(n), repo, err)
	}
	seen.pr, seen.prLoaded = d, true
	return nil
}

const (
	outsideTitle     = "outside_title"
	outsideHead      = "outside_head"
	outsideReviewers = "outside_reviewers"
)

func (a *App) readOutsideItems(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	items, err := writeItems(raw)
	if err != nil {
		return raw, nil
	}
	named := false
	for i, m := range items {
		delete(m, outsideTitle)
		delete(m, outsideHead)
		delete(m, outsideReviewers)
		repo := arg(m, "repo")
		if repo == "" || arg(m, "space") != "" {
			continue
		}
		named = true
		n, _ := strconv.Atoi(arg(m, "number"))
		if n <= 0 {
			continue
		}
		l, err := a.parseLink(repo)
		if err == nil && !l.Repo.Kind.Known() && l.Repo.Host != "" {
			a.probeHost(l.Repo.Host)
		}
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		if err := a.signedInOutside(ctx, l.Repo); err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		c, err := a.repoAPI(l.Repo)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		if err := a.refuseArchived(ctx, c, l.Repo); err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		d, err := c.PRDetail(ctx, l.Repo, n)
		if err != nil {
			w := a.repoWords(l.Repo)
			return nil, fmt.Errorf("item %d: %s can't read %s of %s: %w", i+1, w.Site, w.Ref(n), l.Repo, err)
		}
		m[outsideTitle], m[outsideHead] = d.PR.Title, d.PR.HeadOID
		m[outsideReviewers] = strings.Join(forge.PastReviewers(d), ", ")
	}
	if !named {
		return raw, nil
	}
	return json.Marshal(map[string]any{"items": items})
}

func (a *App) outsideMergeRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	place, err := a.remEnvPlaceOf(sc, "", p[core.ParamRepo])
	if err != nil {
		return row, err
	}
	if !place.outside() {
		m := map[string]any{}
		for k, v := range p {
			if k != core.ParamRepo && k != outsideTitle && k != outsideHead && k != outsideReviewers {
				m[k] = v
			}
		}
		m["space"] = string(place.sp.ID)
		return a.stageRow(sc, core.KindMergePR, m)
	}
	n, _ := strconv.Atoi(p["number"])
	if n <= 0 {
		return row, errors.New("number is required")
	}
	if p["when"] != "" {
		return row, errors.New("when is a step of your worktree's list: a repository outside your spaces merges now, without when")
	}
	w := place.words
	title, head := p[outsideTitle], p[outsideHead]
	delete(p, outsideTitle)
	delete(p, outsideHead)
	delete(p, outsideReviewers)
	place.put(p)
	row.Title = "Merge " + w.Ref(n)
	if title != "" {
		row.Title += " " + title
	}
	row.Detail = place.name()
	switch p["auto_merge"] {
	case "":
	case "off":
		row.Title, row.Verb, row.Detail = "Disable Auto-Merge on "+w.Ref(n), "Disable Auto-Merge", place.name()+" · it stays open"
		return row, nil
	default:
		return row, errors.New(`auto_merge is "off", or left out to merge`)
	}
	switch p["method"] = strings.ToUpper(strings.TrimSpace(p["method"])); p["method"] {
	case "":
		p["method"] = "SQUASH"
	case "SQUASH", "MERGE", "REBASE":
	default:
		return row, fmt.Errorf("method is SQUASH, MERGE or REBASE, not %q", p["method"])
	}
	p["head"] = cmp.Or(p["head"], head)
	row.Detail = place.name() + " · " + strings.ToLower(methodWords(p["method"]))
	row.Editable = []string{"method", "title", "body"}
	return row, nil
}

func (a *App) outsideReviewRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	place, err := a.remEnvPlaceOf(sc, "", p[core.ParamRepo])
	if err != nil {
		return row, err
	}
	if !place.outside() {
		delete(p, core.ParamRepo)
		p["space"] = string(place.sp.ID)
		return a.requestReviewRow(sc, row, p)
	}
	n, _ := strconv.Atoi(p["number"])
	w := place.words
	if n <= 0 {
		return row, errors.New("number is required: the " + w.PR + " to ask about")
	}
	title, past := p[outsideTitle], p[outsideReviewers]
	delete(p, outsideTitle)
	delete(p, outsideHead)
	delete(p, outsideReviewers)
	place.put(p)
	var logins []string
	if raw := p[core.ParamReviewers]; strings.HasPrefix(raw, "[") {
		var list []string
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			return row, errors.New("reviewers is a list of " + w.Site + " logins")
		}
		logins = core.SplitLogins(strings.Join(list, ","))
	} else {
		logins = core.SplitLogins(raw)
	}
	if len(logins) == 0 {
		logins = core.SplitLogins(past)
	}
	if len(logins) == 0 {
		return row, fmt.Errorf("nobody reviewed %s yet: name the reviewers to ask", w.Ref(n))
	}
	p[core.ParamReviewers] = strings.Join(logins, ", ")
	row.Title = core.RequestReviewTitle(logins)
	row.Detail = w.Ref(n) + " · " + place.name()
	if title != "" {
		p["title"] = title
		row.Detail = w.Ref(n) + " " + title + " · " + place.name()
	}
	row.Editable = []string{core.ParamReviewers}
	return row, nil
}

func (a *App) executeOutsideMerge(it core.ApprovalItem, done rowDone) {
	p := it.Params
	n, _ := strconv.Atoi(p["number"])
	act := core.PRAction{Repo: p[core.ParamRepo], Number: n, Kind: core.PRMerge, Method: cmp.Or(p["method"], "SQUASH"), Head: p["head"]}
	if it.MergeTextEdited() {
		act.Title, act.Body = p["title"], p["body"]
	}
	if p["auto_merge"] == "off" {
		act = core.PRAction{Repo: p[core.ParamRepo], Number: n, Kind: core.PRAutoMergeOff}
	}
	a.prActionThen(a.now(), act, func(err error) {
		if err != nil {
			done.onErr(err)
			return
		}
		r := rowResult{}
		if l, lerr := a.parseLink(act.Repo); lerr == nil {
			r.Out = map[string]string{"url": a.forgeFor(l.Repo).PRURL(l.Repo, n)}
		}
		done(r)
	})
}

func (a *App) refuseArchived(ctx context.Context, c forge.API, repo forge.Repo) error {
	return a.refuseWrites(ctx, c, repo, false)
}

func (a *App) refuseWrites(ctx context.Context, c forge.API, repo forge.Repo, issues bool) error {
	if c == nil || repo.Name == "" {
		return nil
	}
	f, err := c.Repository(ctx, repo)
	switch {
	case err != nil:
		return nil
	case f.Archived:
		return errors.New(archivedWords(repo, a.repoWords(repo)))
	case issues && f.IssuesOff:
		w := a.repoWords(repo)
		return errors.New(repo.String() + " has its issues turned off on " + w.Site + ": an owner turns them on in its settings")
	}
	return nil
}

func archivedWords(repo forge.Repo, w forge.Words) string {
	where := "its Settings › General › Advanced › Unarchive project"
	if w.Site == "GitHub" {
		where = "its Settings, Danger Zone › Unarchive this repository"
	}
	return repo.String() + " is archived on " + w.Site + ", so it is read-only: " + w.Site +
		" takes no issue, comment or change there until an owner unarchives it (" + where + ")"
}

func (a *App) whyRefused(ctx context.Context, c forge.API, repo forge.Repo, err error) error {
	var fe *forge.Error
	if err == nil || c == nil || !errors.As(err, &fe) || fe.Status != 403 {
		return err
	}
	w := a.repoWords(repo)
	stop := func(why, retry string) error {
		return stepError{err: errors.New(why), noRetry: true, retryWhy: retry}
	}
	f, ferr := c.Repository(ctx, repo)
	if ferr == nil && f.Archived {
		return stop(archivedWords(repo, w), "it stays archived until an owner unarchives it")
	}
	scopes, known, _ := c.TokenScopes(ctx)
	if known && !writeScope(w.Site, scopes) {
		return stop(readOnlyWords(w, scopes), "the same sign-in is refused again")
	}
	if ferr == nil && f.IssuesOff && strings.Contains(fe.Asked, "/issues") {
		return stop(repo.String()+" has its issues turned off on "+w.Site+": an owner turns them on in its settings", "its issues stay off until then")
	}
	if ferr == nil && lowRole(w.Site, f.Role) {
		return stop(fmt.Sprintf("%s refused it: your role in %s is %s, and %s lets that role do little beyond reading, opening issues and commenting: ask an owner of %s for %s", w.Site, repo, f.Role, w.Site, repo, enoughRole(w.Site)),
			"your role is the same")
	}
	var checked []string
	if ferr == nil {
		checked = append(checked, "it isn't archived")
		if f.Role != "" {
			checked = append(checked, "your role there is "+f.Role)
		}
	}
	if known {
		checked = append(checked, "your sign-in can write")
	}
	why := w.Site + " refused " + cmp.Or(fe.Asked, "it") + " with “" + fe.Message + "” and said nothing more"
	if len(checked) > 0 {
		why += "; bento checked: " + strings.Join(checked, ", ")
	}
	return errors.New(why)
}

func writeScope(site string, scopes []string) bool {
	if site == "GitHub" {
		return slices.Contains(scopes, "repo") || slices.Contains(scopes, "public_repo")
	}
	return slices.Contains(scopes, "api")
}

func readOnlyWords(w forge.Words, scopes []string) string {
	has := "no scope"
	if len(scopes) > 0 {
		has = strings.Join(scopes, ", ")
	}
	if w.Site == "GitHub" {
		return "your GitHub sign-in can only read: its token has " + has + ", not repo. Sign in again with " + core.GitHubSignInLabel + " in the Pull Requests panel"
	}
	return "your " + w.Site + " sign-in can only read: its token has " + has + ", not api. Sign in again in Settings › GitLab (Sign In with glab…, or a token with the api scope)"
}

func lowRole(site, role string) bool {
	switch role {
	case "Guest", "Planner", "Reporter", "read", "triage":
		return true
	}
	return false
}

func enoughRole(site string) string {
	if site == "GitHub" {
		return "write access"
	}
	return "Developer"
}
