package gitdiff

import (
	"fmt"
	"strings"
)

func RebaseStackScript(base string, branches []string, worktrees map[string]string) string {
	q := func(s string) string { return join([]string{s}) }
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	top := branches[len(branches)-1]
	w("set -eu")
	w("git replay -h >/dev/null 2>&1 || [ $? -eq 129 ] || { echo 'Rebase Stack needs git 2.44 or newer (git replay).'; exit 1; }")
	refspecs := []string{"+refs/heads/" + base + ":refs/remotes/origin/" + base}
	for _, br := range branches {
		refspecs = append(refspecs, "+refs/heads/"+br+":refs/remotes/origin/"+br)
	}
	w("echo 'Fetching %s and %d branches…'", base, len(branches))
	w("git fetch --no-tags origin %s", join(refspecs))
	for _, br := range branches {
		local, remote := q("refs/heads/"+br), q("refs/remotes/origin/"+br)
		w("if ! git rev-parse -q --verify %s >/dev/null; then git branch %s %s; fi", local, q(br), remote)
		w("git merge-base --is-ancestor %s %s || { echo %s; exit 1; }", remote, local, q(br+" has commits on origin that are not here: pull them first."))
		if dir, ok := worktrees[br]; ok {
			w("[ -z \"$(git -C %s status --porcelain --untracked-files=no)\" ] || { echo %s; exit 1; }", q(dir), q(br+" has uncommitted changes in "+dir+": commit or stash them first."))
		}
	}
	w("before=$(git rev-parse %s)", q("refs/heads/"+top))
	w("echo 'Replaying the stack onto origin/%s…'", base)
	w("git replay --contained --onto %s %s | git update-ref --stdin", q("refs/remotes/origin/"+base), q("refs/remotes/origin/"+base+".."+"refs/heads/"+top))
	w("[ \"$(git rev-parse %s)\" != \"$before\" ] || echo 'Already up to date.'", q("refs/heads/"+top))
	for _, br := range branches {
		if dir, ok := worktrees[br]; ok {
			w("git -C %s reset -q --hard HEAD", q(dir))
		}
	}
	var leases []string
	for _, br := range branches {
		leases = append(leases, "--force-with-lease="+br+":refs/remotes/origin/"+br)
	}
	w("echo 'Pushing…'")
	w("git push %s origin %s", join(leases), join(branches))
	return b.String()
}
