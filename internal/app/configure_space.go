package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) githubRemote(link string) (forge.Repo, error) { return a.parseRemoteAs(link, "") }

type findingOut struct {
	Finding string  `json:"finding"`
	Why     string  `json:"why,omitempty"`
	File    string  `json:"file,omitempty"`
	OK      bool    `json:"ok,omitempty"`
	Fix     *fixOut `json:"fix,omitempty"`
}

type fixOut struct {
	Key   string `json:"key"`
	Value any    `json:"value,omitempty"`
	Label string `json:"label"`
}

func fixSetting(fx repocheck.Fix, sb core.Sandbox) *fixOut {
	switch fx.Kind {
	case repocheck.FixAllowPorts:
		if sb.Type.Containers() {
			var list []string
			for _, e := range sb.Except {
				list = append(list, e.Address)
			}
			for _, p := range fx.Ports {
				list = append(list, "host.docker.internal:"+strconv.Itoa(p))
			}
			return &fixOut{Key: "sandbox.except", Value: list, Label: "Addresses let through: " + strings.Join(list, ", ")}
		}
		var ports []int
		for _, p := range sb.Ports {
			ports = append(ports, p.Port)
		}
		ports = append(ports, fx.Ports...)
		return &fixOut{Key: "sandbox.ports", Value: ports, Label: fx.Label}
	case repocheck.FixHostNetwork:
		return &fixOut{Key: "sandbox.network", Value: "host", Label: "Network: Host"}
	case repocheck.FixSudo:
		return &fixOut{Key: "sandbox.allow-sudo", Value: true, Label: "Root (sudo): on"}
	case repocheck.FixWebKit:
		return &fixOut{Key: "sandbox.extras", Value: append(slices.Clone(sb.Extras), core.ExtraWebKit), Label: "GPU and extras: WebKit"}
	case repocheck.FixUse:
		return &fixOut{Key: "sandbox.runs-in", Value: string(fx.Type), Label: "Runs in: " + fx.Type.Name()}
	case repocheck.FixAddTool:
		return &fixOut{Key: "tools." + fx.Tool, Value: fx.Spec, Label: "Tool: " + fx.Tool + " " + fx.Spec}
	case repocheck.FixImage:
		return &fixOut{Key: "sandbox.image.dockerfile", Label: "your own image: a Dockerfile FROM bento's (the user writes it)"}
	case repocheck.FixFreeze:
		return &fixOut{Key: "tools." + fx.Tool, Value: fx.Spec, Label: "Tool: " + fx.Tool + " " + fx.Spec + " from mise's registry (propose_tools freezes its files)"}
	case repocheck.FixAddPackage:
		adds := append([]string{fx.Tool}, fx.Also...)
		return &fixOut{Key: "packages", Value: append(slices.Clone(sb.Packages), adds...), Label: "Debian package: " + strings.Join(adds, ", ")}
	case repocheck.FixOwnTool:
		return &fixOut{Key: "tools." + fx.Tool, Label: "Add as Your Own… (propose_tools with source): " + fx.Why}
	}
	return nil
}

type languageOut struct {
	Language    string       `json:"language"`
	FoundFrom   []string     `json:"found_from"`
	Tools       string       `json:"tools,omitempty"`
	Caches      string       `json:"caches,omitempty"`
	BuiltInside string       `json:"built_inside,omitempty"`
	Missing     []findingOut `json:"missing,omitempty"`
}

func languagesOut(files repocheck.Files, sb core.Sandbox, findings []repocheck.Finding) []languageOut {
	out := []languageOut{}
	for _, x := range repocheck.LanguagesOf(files, sb, findings) {
		l := languageOut{Language: x.Language.Name, FoundFrom: x.From}
		for _, ln := range repocheck.Lines(x, sb, func(_, spec string) string { return spec }) {
			switch {
			case ln.Finding != nil:
				f := *ln.Finding
				l.Missing = append(l.Missing, findingOut{Finding: f.Text, Why: f.Help, File: f.File, Fix: fixSetting(f.Fix, sb)})
			case ln.Label == repocheck.LineCaches:
				l.Caches = ln.Text
			case ln.Label == repocheck.LineBuilt:
				l.BuiltInside = ln.Text
			default:
				l.Tools = ln.Text
			}
		}
		out = append(out, l)
	}
	return out
}

type folderOut struct {
	Path         string            `json:"path"`
	Exists       bool              `json:"exists"`
	Nearest      string            `json:"nearest_folder,omitempty"`
	Link         string            `json:"link,omitempty"`
	CloneTo      string            `json:"clone_to,omitempty"`
	AlreadySpace string            `json:"already_a_space,omitempty"`
	Git          bool              `json:"git"`
	Branch       string            `json:"branch,omitempty"`
	Origin       string            `json:"origin,omitempty"`
	TeamSettings map[string]string `json:"team_settings"`
	CheckedFor   string            `json:"checked_for,omitempty"`
	Check        []findingOut      `json:"check"`
	Languages    []languageOut     `json:"languages"`
	Repositories *repositoriesOut  `json:"repositories_inside,omitempty"`
	Scripts      []string          `json:"scripts,omitempty"`
	Note         string            `json:"note,omitempty"`
	Next         string            `json:"next,omitempty"`
}

func (a *App) checkFolder(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Path string `json:"path"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	typed := strings.TrimRight(strings.TrimSpace(args.Path), "/")
	if typed == "" {
		return nil, errors.New("path is a folder (~/src/shop) or a git link")
	}
	var seen newSpaceSeen
	var spaces []core.Space
	var dest, repo string
	var linkErr error
	if err := a.onLoop(ctx, func() {
		seen, spaces = a.newSpaceSeen(), slices.Clone(a.State.Spaces)
		if isLink(typed) {
			dest, repo, linkErr = a.cloneDest(typed)
		}
	}); err != nil {
		return nil, err
	}
	if linkErr != nil {
		return nil, linkErr
	}
	dir, typed, err := a.macFolder(typed)
	if err != nil {
		return nil, err
	}
	out := folderOut{Path: typed, Exists: true, TeamSettings: map[string]string{}, Check: []findingOut{}, Languages: []languageOut{}}
	if isLink(typed) {
		out.Link, out.CloneTo, out.Path = typed, dest, dest
		dir = filepath.Clean(expandPath(a.Files, dest))
		if !a.onDisk(dir) {
			out.Git = true
			out.Origin = repo
			out.Note = "a git link: New Space clones it to " + dest + "; its files are read after the clone, and the repository check runs on the card"
			if !caller.Agent() {
				out.Next = stepLink
			}
			return out, nil
		}
		out.Note = dest + " is there already: what it holds is below; New Space adds that folder instead of cloning"
	}
	r, err := a.Worktrees.Inspect(dir)
	switch {
	case errors.Is(err, worktree.ErrMissing):
		out.Exists, out.Nearest = false, tildePath(a.Files, a.nearestFolder(dir))
		out.Note = core.FolderMissing(typed) + " yet: propose_space creates it, empty, with the folders above it, on Approve. The nearest folder above it that exists is " + out.Nearest
		return out, nil
	case errors.Is(err, worktree.ErrNotFolder):
		return nil, errors.New(core.FolderIsFile(typed))
	case err != nil:
		return nil, err
	}
	for _, sp := range spaces {
		if filepath.Clean(expandPath(a.Files, sp.Path)) == filepath.Clean(r.Root) {
			out.AlreadySpace = sp.Name
		}
	}
	out.Git, out.Branch = r.Git, r.Branch
	if r.Git {
		for _, rm := range a.remotesOf(r.Root) {
			if rm.Name == "origin" {
				out.Origin = rm.Repo
			}
		}
	}
	if home := a.holdsHome(r.Root); home == "" {
		if out.Repositories, err = a.repositoriesInside(ctx, r.Root, out.Path); err != nil {
			return nil, err
		}
	}
	if !caller.Agent() {
		var allowed bool
		if err := a.onLoop(ctx, func() { allowed = a.conciergeReads(r.Root) }); err != nil {
			return nil, err
		}
		out.Next = folderStep(out.Repositories, allowed || r.Git)
	}
	switch {
	case r.Git:
	case out.Repositories == nil:
		out.Note = cmp.Or(out.Note, "the user's whole home folder, or one above it: it wasn't looked through for projects; ask which folder theirs are in")
	case out.Repositories.Total > 0:
		out.Note = cmp.Or(out.Note, "no git repository itself, but it holds some (repositories_inside): each is a project, added as a space of its own")
	default:
		out.Note = cmp.Or(out.Note, "a plain folder: no git, so no worktrees, commits or pull requests")
	}
	team, _ := spacefile.ReadIn(a.Files, r.Root, filepath.Join(r.Root, spacefile.Project.Rel()))
	for k, v := range spacesettings.TeamValues(team) {
		out.TeamSettings[k] = v
		if row, ok := spacesettings.Find(k); ok && row.Script() {
			out.Scripts = append(out.Scripts, k+": "+v+oswords.Say(" (asks the first time it would run on the Mac)"))
		}
	}
	slices.Sort(out.Scripts)
	det := seen.det
	if !seen.detected && seen.settings.DefaultType != core.SandboxNone {
		det = a.sandboxDetect()(ctx)
	}
	sb := sandbox.NewSpaceSandbox(seen.settings, func(t core.SandboxType) bool { return det.Runs(t, seen.settings.Engine) })
	if file, err := a.RepoSandbox(r.Root); err == nil && file.HasSandbox {
		sb = file.Sandbox
	}
	if !sb.On() {
		sb = sandbox.Balanced(core.SandboxDocker)
		sb.Type = core.SandboxDocker
	}
	sb = sandbox.WithNetwork(sb, a.State.Sandboxing.UsualNetwork)
	out.CheckedFor = runsWord(sb.Type)
	files := a.RepoFiles(r.Root)
	findings := repocheck.Check(files, sb)
	for _, f := range findings {
		out.Check = append(out.Check, findingOut{Finding: f.Text, Why: f.Help, File: f.File, OK: f.OK, Fix: fixSetting(f.Fix, sb)})
	}
	out.Languages = languagesOut(files, sb, findings)
	return out, nil
}

func (a *App) macFolder(typed string) (dir, shown string, err error) {
	if isLink(typed) {
		return typed, typed, nil
	}
	dir = filepath.Clean(expandPath(a.Files, typed))
	if !filepath.IsAbs(dir) {
		return "", "", badArguments(fmt.Errorf("%s is relative: write the folder from ~ or / (~/%s, say), or give a git link to clone", typed, typed))
	}
	if strings.HasPrefix(typed, "$") {
		return dir, tildePath(a.Files, dir), nil
	}
	return dir, typed, nil
}

func (a *App) nearestFolder(dir string) string {
	for p := filepath.Dir(dir); ; p = filepath.Dir(p) {
		if fi, err := a.Files.Stat(p); err == nil && fi.IsDir() {
			return p
		}
		if p == filepath.Dir(p) {
			return p
		}
	}
}

type spaceArgs struct {
	Folder   string            `json:"folder"`
	Name     string            `json:"name"`
	Runs     string            `json:"runs"`
	Account  string            `json:"account"`
	Settings []json.RawMessage `json:"settings"`
	Why      string            `json:"why"`
}

func (a *App) proposeSpace(ctx context.Context, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args spaceArgs
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	typed := strings.TrimRight(strings.TrimSpace(args.Folder), "/")
	why := strings.TrimSpace(args.Why)
	runsType, ok := sandboxOfRuns(strings.TrimSpace(args.Runs))
	switch {
	case typed == "":
		return nil, errors.New("folder is the folder (~/src/shop) or a git link to add")
	case !ok:
		return nil, fmt.Errorf("runs is one of %s, not %q", strings.Join(concierge.RunsWords, ", "), args.Runs)
	case !sandbox.OnThisOS(runsType):
		return nil, macSandboxOffThisOS()
	case why == "":
		return nil, errors.New("why is required: the user's words, shown on the card")
	}
	link := isLink(typed)
	var seen newSpaceSeen
	var dest, repo string
	var refused error
	if err := a.onLoop(ctx, func() {
		seen = a.newSpaceSeen()
		if link {
			dest, repo, refused = a.cloneDest(typed)
		}
		if refused == nil && runsType == core.SandboxVM && !a.State.Settings.Beta(core.BetaPrivateVM) {
			refused = errors.New("private_vm is a Beta that is off: the user turns it on in Settings › Beta; or pick another runs")
		}
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	dir, typed, err := a.macFolder(typed)
	if err != nil {
		return nil, err
	}
	if link {
		dir = filepath.Clean(expandPath(a.Files, dest))
		if a.onDisk(dir) {
			return nil, fmt.Errorf("%s is there already: New Space doesn't clone over it; propose_space that folder instead", dest)
		}
	}
	f := core.NewSpaceFacts{Folder: dir, Root: dir, Git: true}
	if !link {
		r, err := a.Worktrees.Inspect(dir)
		switch {
		case errors.Is(err, worktree.ErrMissing):
			r = worktree.Repo{Root: dir}
		case errors.Is(err, worktree.ErrNotFolder):
			return nil, folderIsFile(typed)
		case err != nil:
			return nil, err
		}
		f = core.NewSpaceFacts{Folder: dir, Root: r.Root, Branch: r.Branch, Git: r.Git, Create: errors.Is(err, worktree.ErrMissing)}
		if r.Git && !f.Create {
			f.Waits = waitsAtAdd(a.Files, r.Root, seen.settings)
		}
	}
	if runsType != core.SandboxNone {
		det := seen.det
		if !seen.detected {
			det = a.sandboxDetect()(ctx)
		}
		if !det.Runs(runsType, seen.settings.Engine) {
			return nil, analytics.NewFailure(runsType.Name()+" doesn't run on this Mac now: the user starts it (Settings › Sandboxing), or propose another runs", func(u *reportpb.Usage) { u.ToolFailures.SandboxNotRunning++ })
		}
		st := seen.settings
		st.DefaultType = runsType
		f.Sandbox = sandbox.NewSpaceSandbox(st, func(core.SandboxType) bool { return true })
	}
	var out any
	if err := a.onLoop(ctx, func() {
		out, refused = a.stageNewSpace(a.now(), caller, t, args, typed, dir, link, dest, repo, f)
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	return out, nil
}

func macSandboxOffThisOS() error {
	return analytics.NewFailure(sandbox.MacOnlyWords+": this computer runs "+sandbox.OSName()+"; use on_your_mac, docker or private_vm", func(u *reportpb.Usage) { u.ToolFailures.SandboxNotOnThisSystem++ })
}

func (a *App) stageNewSpace(now time.Time, caller concierge.Caller, t concierge.Tool, args spaceArgs, typed, dir string, link bool, dest, repo string, f core.NewSpaceFacts) (any, error) {
	if sp, ok := a.State.SpaceAtFolder(f.Root, a.expand); ok {
		return nil, fmt.Errorf("%s is already a space: %s", typed, sp.Name)
	}
	if name := strings.TrimSpace(args.Name); name != "" && a.spaceNamed(name) {
		return nil, fmt.Errorf("a space is named %s already: give another name", name)
	}
	draft := core.Space{ID: core.DraftSpaceID, Name: cmp.Or(strings.TrimSpace(args.Name), filepathBase(dir)), Path: dir}
	draft.Sandbox.Type = f.Sandbox.Type
	var settings []core.SettingChange
	for i, b := range args.Settings {
		var it settingItem
		var has map[string]json.RawMessage
		if err := json.Unmarshal(b, &it); err != nil {
			return nil, fmt.Errorf("settings item %d: %w", i+1, err)
		}
		_ = json.Unmarshal(b, &has)
		_, hasValue := has["value"]
		ch, err := a.newSpaceChange(draft, it, hasValue)
		if err != nil {
			return nil, fmt.Errorf("settings item %d: %w", i+1, err)
		}
		if ch.Key == "sandbox.network" && f.Sandbox.On() {
			f.Sandbox.Network, _ = spacefile.NetworkOf(ch.Value)
		}
		settings = append(settings, ch)
	}
	f.Sandbox = sandbox.WithNetwork(f.Sandbox, a.State.Sandboxing.UsualNetwork)
	account := strings.TrimSpace(args.Account)
	if account != "" {
		acc, ok := a.accountByName("", account)
		if !ok {
			return nil, fmt.Errorf("no account %q: list_accounts names them", account)
		}
		account = acc.Name
	}
	facts, _ := json.Marshal(f)
	list, _ := json.Marshal(settings)
	p := map[string]string{
		core.UseParamNewSpace: string(facts), core.UseParamRuns: runsWord(f.Sandbox.Type), core.UseParamWhy: strings.TrimSpace(args.Why),
	}
	if len(settings) > 0 {
		p[core.UseParamSettings] = string(list)
	}
	if account != "" {
		p[core.UseParamAccount] = account
	}
	name := a.freeSpaceName(cmp.Or(strings.TrimSpace(args.Name), filepathBase(dir)), repo)
	if link {
		p[core.UseParamPick], p[core.UseParamRepo], p[core.UseParamURL], p[core.UseParamPath], p[core.UseParamName] = "clone", repo, typed, dest, name
	} else {
		p[core.UseParamPick], p[core.UseParamPath], p[core.UseParamName], p[useParamNameFor] = "folder:"+typed, typed, name, typed
		if f.Create {
			p[core.UseParamCreate] = typed
		}
	}
	row, err := a.useRow(p)
	if err != nil {
		return nil, err
	}
	row.Ref, row.Editable = "space:"+dir, proposedSpaceEditable
	parts := proposedSpaceParts(f.Sandbox.Type, account, len(settings))
	row.Detail = strings.Join(parts, " · ")
	if _, err := a.stageBuilt(now, caller, t, []core.ApprovalItem{row}); err != nil {
		return nil, err
	}
	what := "Add " + typed + " as the space " + name
	if link {
		what = "Clone " + typed + " to " + dest + " and add it as the space " + name
	}
	waits := ""
	switch {
	case link:
		waits = " Its space.yml is " + core.CloneWaitsWords + "."
	case f.Waits > 0:
		waits = " Once added, its space.yml needs the user's review: " + f.WaitsWords() + " They answer in Settings › " + name + " › Overview."
	}
	return oswords.Say(fmt.Sprintf("%s staged: %s (%s); nothing is cloned, written or added until the user approves.%s Stage the other spaces of this request (one propose_space each), then call request_approval with every row, in the order they run.%s%s",
		a.stagedRef(caller.ID, row.Ref), what, strings.Join(parts, ", "), waits, stepCard, a.cardButton(caller.ID))), nil
}

var proposedSpaceEditable = []string{core.UseParamName, core.UseParamRuns, core.UseParamAccount, core.UseParamSettings}

func proposedSpaceParts(runs core.SandboxType, account string, settings int) []string {
	parts := []string{runs.Name()}
	if account != "" {
		parts = append(parts, "account "+account)
	}
	if settings > 0 {
		parts = append(parts, strconv.Itoa(settings)+" settings")
	}
	return parts
}

func (a *App) describeProposedSpace(now time.Time, card core.ApprovalCard, it core.ApprovalItem) {
	f, _ := it.NewSpaceFactsIn()
	settings := core.NewSpaceSettings(it)
	var problem string
	runs, ok := sandboxOfRuns(it.Param(core.UseParamRuns))
	seen := a.newSpaceSeen()
	switch {
	case !ok:
		problem = "how its agents run is one of " + strings.Join(concierge.RunsWords, ", ")
	case !sandbox.OnThisOS(runs):
		problem = sandbox.MacOnlyWords + ": pick another way to run"
	case runs == core.SandboxVM && !a.State.Settings.Beta(core.BetaPrivateVM):
		problem = "Private VM is a Beta that is off: turn it on in Settings › Beta, or pick another way to run"
	case runs != core.SandboxNone && seen.detected && !seen.det.Runs(runs, seen.settings.Engine):
		problem = runs.Name() + " doesn't run on this Mac now: start it in Settings › Sandboxing, or pick another way to run"
	}
	params := map[string]string{}
	if ok && runs != f.Sandbox.Type {
		st := seen.settings
		st.DefaultType = runs
		f.Sandbox = sandbox.NewSpaceSandbox(st, func(core.SandboxType) bool { return true })
	}
	if ok {
		judged := make([]core.SettingChange, len(settings))
		for i, ch := range settings {
			ch.SpaceName = cmp.Or(strings.TrimSpace(it.Param(core.UseParamName)), ch.SpaceName)
			judged[i] = withLets(ch, runs)
		}
		if !slices.Equal(judged, settings) {
			if b, err := json.Marshal(judged); err == nil {
				params[core.UseParamSettings], settings = string(b), judged
			}
		}
	}
	for _, ch := range settings {
		if ch.Key == "sandbox.network" && f.Sandbox.On() {
			f.Sandbox.Network, _ = spacefile.NetworkOf(ch.Value)
		}
		r, found := spacesettings.Find(ch.Key)
		switch {
		case !found:
			problem = cmp.Or(problem, "no setting "+ch.Key+" for a space")
		case r.Takes(ch.Value) != "":
			problem = cmp.Or(problem, ch.Label+": "+r.Takes(ch.Value))
		}
	}
	f.Sandbox = sandbox.WithNetwork(f.Sandbox, a.State.Sandboxing.UsualNetwork)
	if b, err := json.Marshal(f); err == nil && it.Param(core.UseParamNewSpace) != "" && string(b) != it.Param(core.UseParamNewSpace) {
		params[core.UseParamNewSpace] = string(b)
	}
	name := strings.TrimSpace(it.Param(core.UseParamName))
	if name != "" && a.spaceNamed(name) {
		problem = cmp.Or(problem, "a space is named "+name+" already: give another name")
	}
	account := it.Param(core.UseParamAccount)
	if account != "" {
		if _, found := a.accountByName("", account); !found {
			problem = cmp.Or(problem, "no account "+account+": pick one of the list")
		}
	}
	if len(params) > 0 {
		a.apply(now, core.SetRowFacts{CardID: card.ID, ItemID: it.ID, Facts: it.Facts, Params: params})
		card, _ = a.State.Card(card.ID)
		it, _ = card.Item(it.ID)
	}
	title, _ := a.State.UseWords(it)
	detail := strings.Join(proposedSpaceParts(runs, account, len(settings)), " · ")
	a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: title, Detail: detail, Problem: problem})
}

func (a *App) newSpaceChange(draft core.Space, it settingItem, hasValue bool) (core.SettingChange, error) {
	key := strings.TrimSpace(it.Key)
	if err := outOfReach(key, true); err != nil {
		return core.SettingChange{}, err
	}
	r, ok := spacesettings.Find(key)
	switch {
	case !ok:
		return core.SettingChange{}, fmt.Errorf("no setting %q for a space: use the keys get_settings returns for a space", key)
	case r.Files == spacesettings.InMac:
		return core.SettingChange{}, fmt.Errorf("%s is kept by bento on this Mac, not in a file: the user sets it once the space is there", key)
	case strings.TrimSpace(it.Why) == "":
		return core.SettingChange{}, fmt.Errorf("%s: why is required", key)
	case key == "sandbox.runs-in":
		return core.SettingChange{}, errors.New("sandbox.runs-in is propose_space's runs")
	}
	if strings.HasPrefix(key, "sandbox.secrets.") {
		return core.SettingChange{}, errors.New("a secret is added once the space is there: propose_settings with its key, after the user approved the space")
	}
	if !hasValue {
		return core.SettingChange{}, fmt.Errorf("%s: value is required", key)
	}
	text := spaceText(key, it.Value)
	if why := r.Takes(text); why != "" {
		return core.SettingChange{}, fmt.Errorf("%s: %s", key, why)
	}
	if key == "account" {
		return core.SettingChange{}, errors.New("account is propose_space's account")
	}
	ch := spacesettings.NewSpaceChange(key, text)
	ch.SpaceID, ch.SpaceName, ch.Why = draft.ID, draft.Name, strings.TrimSpace(it.Why)
	return withLets(ch, draft.Sandbox.Type), nil
}

func (a *App) executeProposedSpace(now time.Time, it core.ApprovalItem, done rowDone) {
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	if pick.Folder == "" {
		a.addProposedSpace(now, it, done)
		return
	}
	dir := filepath.Clean(expandPath(a.Files, pick.Folder))
	by := a.changeByNow()
	f, _ := it.NewSpaceFactsOf(dir)
	a.background(func() {
		if f.Create {
			if err := a.Files.MkdirAll(dir, 0o755); err != nil {
				a.post(func() { done.onErr(fmt.Errorf("couldn't create %s: %w", pick.Folder, err)) })
				return
			}
		}
		_, err := a.Worktrees.Inspect(dir)
		a.post(func() {
			switch {
			case errors.Is(err, worktree.ErrMissing):
				done.onErr(folderMissing(pick.Folder))
				return
			case errors.Is(err, worktree.ErrNotFolder):
				done.onErr(folderIsFile(pick.Folder))
				return
			case err != nil:
				done.onErr(err)
				return
			}
			if sp, ok := a.State.SpaceAtFolder(dir, a.expand); ok {
				done.onErr(fmt.Errorf("%s is a space already: %s", pick.Folder, sp.Name))
				return
			}
			defer a.actAs(by)()
			a.addProposedSpace(a.now(), it, done)
		})
	})
}

func (a *App) addProposedSpace(now time.Time, it core.ApprovalItem, done rowDone) {
	by := a.changeByNow()
	a.executeUse(now, it, func(r rowResult) {
		if r.Err != nil {
			done(r)
			return
		}
		id := core.ID(r.Out["space"])
		sp, ok := a.State.Space(id)
		if !ok {
			done.onErr(errors.New("the space was not added"))
			return
		}
		now := a.now()
		if name := strings.TrimSpace(it.Param(core.UseParamName)); name != "" && name != sp.Name && !a.spaceNamed(name) {
			restore := a.actAs(by)
			err := a.Dispatch(now, core.RenameSpace{ID: sp.ID, Name: name})
			restore()
			if err != nil {
				done.onErr(fmt.Errorf("%s was added; it wasn't named %s: %w", sp.Name, name, err))
				return
			}
			sp, _ = a.State.Space(id)
		}
		var changes []core.SettingChange
		if want, _ := sandboxOfRuns(it.Param(core.UseParamRuns)); want != sp.Sandbox.Type {
			word := map[core.SandboxType]string{core.SandboxNone: "none", core.SandboxMac: "mac", core.SandboxDocker: "docker", core.SandboxVM: "vm"}[want]
			changes = append(changes, core.SettingChange{Key: "sandbox.runs-in", Value: word})
		}
		if acc := it.Param(core.UseParamAccount); acc != "" {
			b, _ := json.Marshal(acc)
			changes = append(changes, core.SettingChange{Key: "account", Value: string(b)})
		}
		changes = append(changes, core.NewSpaceSettings(it)...)
		for _, ch := range changes {
			ch.SpaceID, ch.SpaceName, ch.Side = sp.ID, sp.Name, core.SideYou
			restore := a.actAs(changeBy{by: by.by, agent: by.agent, why: cmp.Or(ch.Why, by.why)})
			err := a.writeSettingChange(now, ch)
			restore()
			if err != nil {
				done.onErr(fmt.Errorf("%s was added; %s wasn't set: %w", sp.Name, ch.Key, err))
				return
			}
		}
		done(r)
	})
}

type spaceServerOut struct {
	Name        string `json:"name"`
	Address     string `json:"address,omitempty"`
	From        string `json:"from"`
	WaitsReview bool   `json:"waits_review"`
	State       string `json:"state,omitempty"`
	Reads       string `json:"reads"`
	Changes     string `json:"changes"`
	Deletes     string `json:"deletes"`
}

func (a *App) groupRule(sp core.Space, server string, mark core.MCPMark, yours bool) string {
	p := a.State.Permission(core.PermissionCall{Caller: core.CallerConcierge, SpaceID: sp.ID, Server: server, Mark: mark, Yours: yours})
	switch {
	case p.Off():
		return "off"
	case p.Runs():
		return "runs"
	}
	return "asks"
}

func (a *App) waitsReview(sp core.Space, x mcp.Use) bool {
	if x.Route != mcp.Off || mcp.Refused(x.Why) {
		return false
	}
	decided, _ := a.State.MCPConsented(sp.ID, "", x.Name, x.Hash())
	return !decided
}

func (a *App) spaceServers(caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Space string `json:"space"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	sp, err := a.findSpace(a.scopeOf(caller.ID), args.Space)
	if err != nil {
		return nil, err
	}
	plan, ok := a.MCPSpacePlan(sp.ID)
	if !ok {
		a.RefreshMCPSpacePlan(sp.ID)
		return nil, errors.New("bento is reading " + sp.Name + "'s .mcp.json and the user's Claude config now: ask again in a moment")
	}
	out := []spaceServerOut{}
	for _, x := range plan.Uses {
		yours := x.Yours()
		o := spaceServerOut{Name: x.Name, Address: cmp.Or(x.URL, x.CommandLine()), From: mcpFrom(string(x.Source)), WaitsReview: a.waitsReview(sp, x),
			Reads: a.groupRule(sp, x.Name, core.MarkReadOnly, yours), Changes: a.groupRule(sp, x.Name, core.MarkNone, yours), Deletes: a.groupRule(sp, x.Name, core.MarkDestructive, yours)}
		switch x.Route {
		case mcp.Off:
			switch {
			case mcp.Refused(x.Why):
				o.State = x.Why
			case !o.WaitsReview:
				o.State = "the user said never in this space"
			}
		case mcp.TurnedOff:
			o.State = "every tool turned off by the user"
		case mcp.NotHere:
			o.State = "not in this space's sandbox"
		}
		out = append(out, o)
	}
	return map[string]any{"space": sp.Name, "servers": out}, nil
}

func (a *App) proposePermission(now time.Time, caller concierge.Caller, t concierge.Tool, raw json.RawMessage) (any, error) {
	var args struct {
		Space   string `json:"space"`
		Server  string `json:"server"`
		Use     string `json:"use"`
		Reads   string `json:"reads"`
		Changes string `json:"changes"`
		Deletes string `json:"deletes"`
		Where   string `json:"where"`
		Why     string `json:"why"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	sc := a.scopeOf(caller.ID)
	sp, err := a.findSpace(sc, args.Space)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Where) == "everywhere" && (args.Changes != "" || args.Deletes != "") {
		return nil, errEverywhereBeyondReads
	}
	server := strings.TrimSpace(args.Server)
	plan, planned := a.MCPSpacePlan(sp.ID)
	if !planned {
		a.RefreshMCPSpacePlan(sp.ID)
		return nil, errors.New("bento is reading " + sp.Name + "'s servers now: ask again in a moment")
	}
	i := slices.IndexFunc(plan.Uses, func(x mcp.Use) bool { return x.Name == server })
	if i < 0 {
		return nil, fmt.Errorf("no server %q in %s: list_mcp_servers names them", server, sp.Name)
	}
	use := plan.Uses[i]
	waits := a.waitsReview(sp, use)
	switch {
	case waits && args.Use == "":
		return nil, fmt.Errorf("%s waits for the user's review in %s: give use (this_space, only_for_a_task, never_here) first", server, sp.Name)
	case args.Use != "" && !slices.Contains(concierge.UseWords, args.Use):
		return nil, fmt.Errorf("use is one of %s, not %q", strings.Join(concierge.UseWords, ", "), args.Use)
	case args.Use != "" && !waits:
		return nil, fmt.Errorf("%s doesn't wait for a review in %s: leave use out and give reads, changes or deletes", server, sp.Name)
	case args.Use == "" && args.Reads == "" && args.Changes == "" && args.Deletes == "":
		return nil, errors.New("give reads, changes or deletes (off, asks, runs), or use for a server waiting for review")
	}
	why := strings.TrimSpace(args.Why)
	var rows []core.ApprovalItem
	if args.Use != "" {
		row, err := a.serverReviewRow(sp, use, args.Use, why)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	for _, g := range []struct {
		rule  string
		group core.MCPGroup
	}{{args.Reads, core.GroupReadOnly}, {args.Changes, core.GroupNotMarked}, {args.Deletes, core.GroupDestructive}} {
		if g.rule == "" || args.Use == "never_here" {
			continue
		}
		m := map[string]any{"space": string(sp.ID), "server": server, "group": string(g.group), "rule": g.rule, "where": cmp.Or(args.Where, "space"), "why": why}
		row, err := a.stageRow(sc, core.KindPermission, m)
		if err != nil {
			return nil, err
		}
		row.Kind = core.KindPermission
		rows = append(rows, row)
	}
	if _, err := a.stageBuilt(now, caller, t, rows); err != nil {
		return nil, err
	}
	var refs []string
	for _, row := range rows {
		refs = append(refs, row.Title)
	}
	card, _ := a.State.ProposalOf(caller.ID)
	return fmt.Sprintf("staged: %s. Permissions always ask: when everything for this request is staged, call request_approval with every row, in the order they run.\n%s",
		strings.Join(refs, "; "), nextOrder(card)), nil
}

func (a *App) serverReviewRow(sp core.Space, use mcp.Use, word, why string) (core.ApprovalItem, error) {
	if why == "" {
		return core.ApprovalItem{}, errors.New("why is required: one sentence the user reads on the card")
	}
	p := map[string]string{"space": string(sp.ID), "server": use.Name, "hash": use.Hash(), ParamServerUse: word, "why": why}
	title := map[string]string{"this_space": "Use " + use.Name + " in " + sp.Name, "only_for_a_task": "Use " + use.Name + " for one task in " + sp.Name, "never_here": "Never use " + use.Name + " in " + sp.Name}[word]
	detail := map[string]string{
		"this_space":      "every agent of " + sp.Name + " gets it from its next start, until you change it on " + sp.Name + "'s MCP and permissions page",
		"only_for_a_task": "the agent that waits for it gets it, for that worktree only",
		"never_here":      "no agent of " + sp.Name + " gets it; you can change it on the space's MCP and permissions page",
	}[word]
	if word == "only_for_a_task" {
		wt, ok := a.waitingTask(sp, use.Name)
		if !ok {
			return core.ApprovalItem{}, fmt.Errorf("no agent of %s waits for %s now, so there is no task to give it: use this_space or never_here", sp.Name, use.Name)
		}
		p["worktree"] = string(wt)
	}
	return core.ApprovalItem{Kind: core.KindPermission, Title: title, Detail: detail + ". Its why: " + why, Params: p}, nil
}

const ParamServerUse = "use"

func (a *App) waitingTask(sp core.Space, server string) (core.ID, bool) {
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				for _, x := range p.MCP {
					if x.Name == server && mcp.Route(x.Route) == mcp.Off && !mcp.Refused(x.Why) {
						return wt.ID, true
					}
				}
			}
		}
	}
	return "", false
}

func (a *App) executeServerReview(now time.Time, it core.ApprovalItem, done rowDone) {
	scope := map[string]core.MCPScope{"this_space": core.MCPForSpace, "only_for_a_task": core.MCPForTask, "never_here": core.MCPNever}[it.Param(ParamServerUse)]
	cmd := core.DecideMCPServer{SpaceID: core.ID(it.Param("space")), Name: it.Param("server"), Hash: it.Param("hash"), Scope: scope, At: now}
	if scope == core.MCPForTask {
		cmd.WorktreeID = core.ID(it.Param("worktree"))
	}
	if err := a.Dispatch(now, cmd); err != nil {
		done.onErr(err)
		return
	}
	done(rowResult{Note: "it holds from each agent's next start"})
}
