package gitlab

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type Provider struct {
	Hosts   []string
	Keyring Keyring
	Glab    GlabRun
}

var _ forge.Provider = Provider{}

var _ forge.API = (*Client)(nil)

func (Provider) Kind() forge.Kind { return forge.KindGitLab }

func (Provider) Name() string { return "GitLab" }

func (p Provider) Serves(host string) bool {
	host = strings.ToLower(host)
	return host == "gitlab.com" || slices.ContainsFunc(p.Hosts, func(h string) bool { return strings.ToLower(h) == host })
}

var scpLike = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

func (Provider) ParseRemote(raw string) (forge.Repo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return forge.Repo{}, errors.New("empty remote")
	}
	var host, p string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return forge.Repo{}, err
		}
		host, p = u.Hostname(), u.Path
	} else {
		m := scpLike.FindStringSubmatch(raw)
		if m == nil {
			return forge.Repo{}, fmt.Errorf("not a git remote: %q", raw)
		}
		host, p = m[1], m[2]
	}
	p = strings.TrimSuffix(strings.Trim(p, "/"), ".git")
	r, ok := repoOf(strings.ToLower(host), p)
	if !ok {
		return forge.Repo{}, fmt.Errorf("remote %q has no group/project", raw)
	}
	return r, nil
}

func repoOf(host, fullPath string) (forge.Repo, bool) {
	at := strings.LastIndexByte(fullPath, '/')
	if host == "" || at <= 0 || at == len(fullPath)-1 || strings.Contains(fullPath, "//") {
		return forge.Repo{}, false
	}
	return forge.Repo{Kind: forge.KindGitLab, Host: host, Owner: fullPath[:at], Name: fullPath[at+1:]}, true
}

func (Provider) ParseLink(raw string) (forge.Link, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return forge.Link{}, fmt.Errorf("not a GitLab link: %q", raw)
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	project, page, hasPage := strings.Cut(strings.Trim(u.Path, "/"), "/-/")
	r, ok := repoOf(host, strings.TrimSuffix(project, ".git"))
	if !ok {
		return forge.Link{}, fmt.Errorf("no group/project in %q", raw)
	}
	l := forge.Link{Repo: r}
	if !hasPage {
		return l, nil
	}
	parts := strings.Split(page, "/")
	switch parts[0] {
	case "merge_requests":
		l.Pull = true
	case "issues", "work_items":
	default:
		return forge.Link{}, fmt.Errorf("not a merge request, an issue or a project: %q", raw)
	}
	if len(parts) < 2 {
		return forge.Link{}, fmt.Errorf("no number in %q", raw)
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n <= 0 {
		return forge.Link{}, fmt.Errorf("no number in %q", raw)
	}
	l.Number = n
	return l, nil
}

func (Provider) PRURL(r forge.Repo, number int) string {
	return fmt.Sprintf("%s/-/merge_requests/%d", r.URL(), number)
}

func (Provider) IssueURL(r forge.Repo, number int) string {
	return fmt.Sprintf("%s/-/issues/%d", r.URL(), number)
}

func (Provider) FilesURL(r forge.Repo, ref string) string { return r.URL() + "/-/blob/" + ref + "/" }

func (Provider) HeadRef(number int) string { return fmt.Sprintf("refs/merge-requests/%d/head", number) }

func (Provider) Connect(c forge.Connection) forge.API {
	return &Client{Host: c.Host, Token: c.Token, HTTP: c.HTTP, Renew: c.Renew, Machine: c.Machine}
}

var Words = forge.Words{Site: "GitLab", PR: "merge request", PRs: "merge requests", PRTitle: "Merge Request", PRsTitle: "Merge Requests", Short: "MR", RefMark: "!", Update: "Rebase"}

func (Provider) View() forge.HostView {
	lacks := map[forge.Capability]string{
		forge.CanViewed:        "GitLab keeps Viewed in your browser only",
		forge.CanStackWrites:   "GitLab stacks merge requests by their target branch",
		forge.CanUpdateByMerge: "GitLab can only rebase a merge request's branch",
		forge.CanPickMethod:    "GitLab merges as the project is set: Settings › Merge requests on GitLab",
	}
	return forge.HostView{Kind: forge.KindGitLab, Words: Words, Lacks: lacks}
}

func (Provider) Limits() forge.Limits {
	return forge.Limits{CheckAttachment: CheckAttachment}
}

func (Provider) SettingsPage() string { return "Settings › GitLab" }
func (Provider) SignInLabel() string  { return "Sign In to GitLab…" }
