package spacefile

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type Agent struct {
	Command string
	Dir     string
	Effort  string
}

type Worktree struct {
	Path     string
	OnCreate string
	OnRemove string
}

const DefaultPath = ".worktrees/{{ branch }}"

type Config struct {
	Agent        Agent
	Sandbox      core.Sandbox
	Worktree     Worktree
	Account      string
	Accounts     []core.Account
	MCP          core.MCPSettings
	Run          string
	RunName      string
	Icon, Colour string
	Review       Review
	Unknown      []Unknown
}

type Error struct {
	Path     string
	Line     int
	Msg      string
	Conflict bool
	Typo     bool
	Invalid  bool
	Err      error
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s line %d: %s", e.Path, e.Line, e.Msg)
	}
	return fmt.Sprintf("%s: %s", e.Path, e.Msg)
}

func (e *Error) Place() (path string, line int, msg string) { return e.Path, e.Line, e.Msg }

type Problem struct {
	Path     string
	Line     int
	Msg      string
	Conflict bool
	Typo     bool
	Invalid  bool
}

func ProblemOf(err error) Problem {
	var at interface {
		Place() (path string, line int, msg string)
	}
	if errors.As(err, &at) {
		path, line, msg := at.Place()
		var e *Error
		isE := errors.As(err, &e)
		return Problem{Path: path, Line: line, Msg: msg, Conflict: isE && e.Conflict, Typo: isE && e.Typo, Invalid: isE && e.Invalid}
	}
	return Problem{Msg: err.Error()}
}

func (p Problem) Head() string {
	if p.Path == "" {
		return "This space's settings have an error"
	}
	if p.Conflict {
		return filepath.Base(p.Path) + " has a merge conflict"
	}
	if p.Typo {
		return filepath.Base(p.Path) + " has a sandbox key Bento doesn't know"
	}
	return filepath.Base(p.Path) + " has an error"
}

func (p Problem) Detail() string {
	if p.Line > 0 {
		return fmt.Sprintf("line %d: %s", p.Line, p.Msg)
	}
	return p.Msg
}

func (p Problem) String() string { return p.Head() + ": " + p.Detail() }

const Keys = `agent:      command, dir, effort: low | medium | high | xhigh | max   # in its sandbox too
run:        command the Run button starts, on your Mac, in the active worktree
run-name:   what menus call it, "Build and run"; the command itself when left out
icon:       auto | letters | a Phosphor icon's name (phosphoricons.com): database, git-branch   # the space's tile
colour:     auto | blue | indigo | purple | magenta | pink | orange | brown | teal | mint | forest
account:    name of an account: one below, or one of this Mac's
accounts:   {name: {for: claude | codex | your agent's command, kind: plan | api-key | gateway,
             key: script | {script | env | file | terminal: true, as: variable, variable: NAME, keep: minutes | until-quit},
             gateway: {url, opus, sonnet, haiku, model}, gets: {NAME: value}}}
sandbox:
  runs-in:  none | mac | docker | vm
  network:  open | no-local | host | listed | {internet: listed-addresses | https | every-port, mac-ports: true, local-network: true}   # required once runs-in is set; the parts: another network
  except:   [addresses no-local lets through]
  ports:    [3000, {port: 4321, name: web, keep: true}]
  docker:   none | socket
  allow-sudo: true                                # sudo works in a Docker container (root inside it only)
  edits-and-commands: ask | allow                 # allow: agents in the sandbox edit files and run commands without asking; space.local.yml only
  git:      read-only | hidden | commit
  worktrees: hidden | read | write                # the other worktrees
  home:     live | none | shared                  # what of ~/.claude (Codex: ~/.codex) the agent gets
  skills:   read | off | write                    # the skills in your home folder: ~/.claude/skills and where its links lead (Codex: ~/.agents/skills, ~/.codex/skills)
  tools:    space | all | off                     # bento's tools
  other-spaces: {every | ~/a/space's/folder: [know, see, read]}   # what agents reach of your other spaces; space.local.yml only
  image:    dockerfile, context, tag, user, own-claude, args: {NAME: value | {run: command on the Mac, every: 6h}}
  agent:    the agent's command line inside, over agent.command (older)
  env:      {NAME: value | {from-mac: true}}
  caches:   {name: fresh | gomac | mac-read | copy | shared | mac | off | {path, volume, start, env}}
  built-inside: [folders of the worktree kept in the sandbox]
  folders:  {~/on/the/mac: /inside | ~/inside | {at: /inside, read-only: true}}   # ~: each side's home
  secrets:  {NAME: command on the Mac | {run, env, keychain, from-file: /or/~/path on the Mac (tried in this order as written), file: /inside/path, for: agent | all | services, required, signin, then}}
  setup:    script run where the agent runs, before it, at every start; a failing line stops the start
  services: {name: {run: command on the Mac, health: url, secrets: [NAME]}}
  limits:   memory-mb, cpus, memory-percent, cpus-percent
  vm:       cpus (a number or max), memory-gb, disk-gb, stop-after-min
  extras:   [gpu, webkit, terminals]               # gpu: Metal on the Mac, the engine host's in Docker; the rest Mac sandbox only
mcp:
  through:     bento | agent                    # who holds the servers' credentials
  hold-writes: yes | no                          # old word: no is runs for not-marked and destructive
  read-only:   off | asks | runs                 # every server's tools by their mark (All servers)
  not-marked:  off | asks | runs
  destructive: off | asks | runs
  servers:     {name: bento | agent | {through, hold-writes, read-only, not-marked, destructive, tools: {tool: off | asks | runs}}}
               # a project's runs on one of your own servers counts as asks
worktree:
  path:      .worktrees/{{ branch }}               # relative to the main checkout; {{ repo }} too
  on-create: script or .bento/file, on the Mac, in the new checkout, before its first agent
  on-remove: script or .bento/file, on the Mac, in the checkout, before it is removed
tools:      {node: 24, python: "3.14", go: latest}  # bento's catalogue: latest, lts, 24, 24.11 or 24.11.1
            # bento's image (Docker, the VM) has no languages: name every one the project runs
            # npm:<package> is a package from npm, with node beside it
            # any other tool is from mise's registry and needs its files frozen: propose_tools, or Image and tools' search
tool-updates: {npm:@openai/codex: after-3-days}  # a tool that takes newer releases by itself: after-3-days or at-once; left out, bento asks before each
packages:   [postgresql-client]                # apt names, a layer on bento's image; Docker and the VM only
frozen:     {tool: {for, version, backend, files: {linux-arm64: {url, checksum}}}}  # written by bento: each tool's files, checked at every start; an npm tool has graph: {digest, manifest, lock} in place of files, a Go tool go-mod: {module, sum, mod-sum, go-sum, go}
review:
  disabled:  ["**/testdata/**"]                    # built-in or .gitattributes globs switched off here
  patterns:  [{glob: "**/gen-*.go", is: generated | vendored | lock | fixture | always-review, command: make gen}]
             # command: what made a generated pattern's files, run from the worktree's root; optional
  rules:     {rule: fold | lower | off | {effect: lower, points: -3}}
Keys bento doesn't know are ignored, and kept when bento writes the file.
Each script on the Mac asks the first time it would run, for its exact text. A script written in the file stops at its first failing line.`

type decoder struct {
	rel     string
	unknown *[]Unknown
}

type Unknown struct {
	Path string
	Key  string
	Line int
}

func (u Unknown) String() string {
	if u.Line > 0 {
		return fmt.Sprintf("%s (line %d)", u.Key, u.Line)
	}
	return u.Key
}

func (c Config) UnknownError() error {
	if len(c.Unknown) == 0 {
		return nil
	}
	u := c.Unknown[0]
	return &Error{Path: u.Path, Line: u.Line, Msg: fmt.Sprintf("unknown key %q", u.Key)}
}

func (d decoder) ignore(k *yaml.Node, parent string) error {
	key := k.Value
	if parent != "" {
		key = parent + "." + key
	}
	if d.unknown != nil {
		*d.unknown = append(*d.unknown, Unknown{Path: d.rel, Key: key, Line: k.Line})
	}
	return nil
}

func (d decoder) errf(n *yaml.Node, format string, args ...any) error {
	line := 0
	if n != nil {
		line = n.Line
	}
	return &Error{Path: d.rel, Line: line, Msg: fmt.Sprintf(format, args...)}
}

func (d decoder) refusef(n *yaml.Node, format string, args ...any) error {
	err := d.errf(n, format, args...)
	err.(*Error).Invalid = true
	return err
}

var variableRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (d decoder) variable(n *yaml.Node, what, name string) error {
	if variableRe.MatchString(name) {
		return nil
	}
	return d.refusef(n, "%s: %q isn't a variable's name: letters, digits and _, not starting with a digit", what, name)
}

func macPathProblem(p string) string {
	if padded(p) || !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "~/") {
		return fmt.Sprintf("is a path on your Mac that starts with / or ~/, not %q", p)
	}
	c := plainMacPath(p)
	if slices.Contains(strings.Split(c, "/"), "..") {
		return fmt.Sprintf("is a path with no .. step in it, not %q", p)
	}
	if c != p {
		return fmt.Sprintf("is a path with no .. or . step in it: %s, not %q", c, p)
	}
	return ""
}

func HTTPSProblem(u string) string {
	if !strings.HasPrefix(u, "https://") {
		return fmt.Sprintf("is an https:// address, not %q", u)
	}
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return fmt.Sprintf("is https:// and a host, not %q", u)
	}
	if p.User != nil {
		return fmt.Sprintf("has no name or password before its host (%s), not %q", p.Host, u)
	}
	return ""
}

func padded(p string) bool {
	return p != strings.TrimFunc(p, func(r rune) bool { return unicode.IsSpace(r) || said.Unseen(r) })
}

func worktreePathProblem(t string) string {
	t = path.Clean(worktreeHole.ReplaceAllString(strings.TrimSpace(t), "x"))
	steps := strings.Split(t, "/")
	loaded := func(step string) bool { return core.HiddenStep(step) || core.SameName(step, "Library") }
	system := func(step string) bool {
		return slices.ContainsFunc(systemFolders, func(f string) bool { return core.SameName(f, step) })
	}
	hidden := func(from int) string {
		for i := from; i < len(steps); i++ {
			if core.HiddenStep(steps[i]) {
				return "is in " + strings.Join(steps[:i+1], "/") + ", a hidden folder programs may load from"
			}
		}
		return ""
	}
	switch {
	case steps[0] == "~" && len(steps) > 1 && loaded(steps[1]):
		return "is in ~/" + steps[1] + ", a folder programs on your Mac load from"
	case steps[0] == "~":
		return hidden(1)
	case steps[0] == "" && len(steps) > 1 && system(steps[1]):
		return "is in /" + steps[1] + ", the system's own folder"
	case steps[0] == "" && len(steps) > 3 && (core.SameName(steps[1], "Users") || core.SameName(steps[1], "home")) && loaded(steps[3]):
		return "is in a home folder's " + steps[3] + ", a folder programs load from"
	case steps[0] == "":
		return hidden(1)
	case steps[0] == "..":
		i := 0
		for i < len(steps) && steps[i] == ".." {
			i++
		}
		for j := i; j < len(steps); j++ {
			if core.HiddenStep(steps[j]) || j == i && loaded(steps[j]) {
				return "climbs out of the checkout into " + steps[j] + ", a folder programs may load from"
			}
		}
	default:
		for _, s := range steps {
			if core.LoadedFolder(s) {
				return "is in " + s + " inside the checkout, a folder agents and tools load from"
			}
		}
	}
	return ""
}

func WorktreeBranchLast(t string) bool {
	t = strings.TrimRight(strings.TrimSpace(t), "/")
	return worktreeBranchHole.MatchString(t[strings.LastIndex(t, "/")+1:])
}

var worktreeBranchHole = regexp.MustCompile(`\{\{\s*branch(\s*\|\s*sanitize)?\s*\}\}`)

var worktreeHole = regexp.MustCompile(`\{\{[^}]*\}\}`)

var systemFolders = []string{"System", "Library", "etc", "usr", "bin", "sbin", "private", "var", "opt", "Applications", "dev", "proc", "sys", "boot", "root"}

func plainMacPath(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return "~/" + path.Clean(rest)
	}
	return path.Clean(p)
}

func oneSegment(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

func inRepository(p string) bool {
	return filepath.IsLocal(filepath.Clean(p))
}

func bentoImage(ref string) bool {
	r := strings.ToLower(strings.TrimSpace(ref))
	for _, p := range []string{"docker.io/", "index.docker.io/", "registry-1.docker.io/", "localhost/"} {
		r = strings.TrimPrefix(r, p)
	}
	r = strings.TrimPrefix(r, "library/")
	name, _, _ := strings.Cut(r, "@")
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	return name == "bento" || strings.HasPrefix(name, "bento/")
}

func (d decoder) pairs(n *yaml.Node, what string, each func(key string, k, v *yaml.Node) error) error {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return d.errf(n, "%s must be a list of keys", what)
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if seen[k.Value] {
			return d.errf(k, "%q is there twice", k.Value)
		}
		seen[k.Value] = true
		if err := each(k.Value, k, v); err != nil {
			return err
		}
	}
	return nil
}

func (d decoder) str(n *yaml.Node, what string) (string, error) {
	if n.Kind != yaml.ScalarNode {
		return "", d.errf(n, "%s must be one value", what)
	}
	if n.Tag == "!!null" {
		return "", nil
	}
	return n.Value, nil
}

func (d decoder) integer(n *yaml.Node, what string) (int, error) {
	s, err := d.str(n, what)
	if err != nil {
		return 0, err
	}
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, d.errf(n, "%s must be a whole number, not %q", what, s)
	}
	return v, nil
}

func (d decoder) percent(n *yaml.Node, what string) (int, error) {
	s, err := d.str(n, what)
	if err != nil {
		return 0, err
	}
	v, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	if err != nil || v < 1 || v > 100 {
		return 0, d.errf(n, "%s must be a percent from 1 to 100, not %q", what, s)
	}
	return v, nil
}

func (d decoder) boolean(n *yaml.Node, what string) (bool, error) {
	s, err := d.str(n, what)
	if err != nil {
		return false, err
	}
	if on, ok := BoolWord(s); ok {
		return on, nil
	}
	return false, d.errf(n, "%s must be true or false, not %q", what, s)
}

func (d decoder) strings(n *yaml.Node, what string) ([]string, error) {
	if n.Kind == yaml.ScalarNode {
		s, err := d.str(n, what)
		if err != nil || s == "" {
			return nil, err
		}
		return []string{s}, nil
	}
	if n.Kind != yaml.SequenceNode {
		return nil, d.errf(n, "%s must be a list", what)
	}
	var out []string
	for _, e := range n.Content {
		s, err := d.str(e, what)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func one[T any](d decoder, n *yaml.Node, what string, table map[string]T, order ...string) (T, error) {
	var zero T
	s, err := d.str(n, what)
	if err != nil {
		return zero, err
	}
	if v, ok := table[s]; ok {
		return v, nil
	}
	return zero, d.errf(n, "%s is %s, not %q", what, strings.Join(order, ", "), s)
}

func (d decoder) config(doc *yaml.Node) (c Config, err error) {
	var toolchains, toolUpdates map[string]string
	var frozen map[string]core.FrozenTool
	var frozenPkgs *core.FrozenPackages
	var packages []string
	if d.unknown == nil {
		d.unknown = &[]Unknown{}
	}
	defer func() { c.Unknown = *d.unknown }()
	if doc == nil || doc.Kind == 0 {
		return c, nil
	}
	root := doc
	if doc.Kind == yaml.DocumentNode {
		if len(doc.Content) == 0 {
			return c, nil
		}
		root = doc.Content[0]
	}
	err = d.pairs(root, "the file", func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "agent":
			return d.pairs(v, "agent", func(key string, k, v *yaml.Node) (err error) {
				switch key {
				case "command":
					if c.Agent.Command, err = d.str(v, "agent.command"); err == nil && strings.TrimSpace(c.Agent.Command) == "" {
						err = d.errf(v, "agent.command must not be empty")
					}
				case "dir":
					c.Agent.Dir, err = d.str(v, "agent.dir")
				case "effort":
					if c.Agent.Effort, err = d.str(v, "agent.effort"); err == nil && core.CheckEffort(c.Agent.Effort) != nil {
						err = d.errf(v, "agent.effort is %s", strings.Join(core.EffortLevels, ", "))
					}
				default:
					err = d.ignore(k, "agent")
				}
				return err
			})
		case "sandbox":
			sb, err := d.sandbox(v)
			c.Sandbox = sb
			return err
		case "worktree":
			return d.pairs(v, "worktree", func(key string, k, v *yaml.Node) (err error) {
				switch key {
				case "path":
					if c.Worktree.Path, err = d.str(v, "worktree.path"); err == nil {
						if !WorktreeBranchLast(c.Worktree.Path) {
							err = d.refusef(v, "worktree.path %q needs {{ branch }} in its last step, as .worktrees/{{ branch }} or ../{{ repo }}.{{ branch }}: each worktree is a folder of its own, and nothing after its branch can lead it elsewhere", c.Worktree.Path)
						} else if why := worktreePathProblem(c.Worktree.Path); why != "" {
							err = d.refusef(v, "worktree.path %q %s: a worktree holds the repository's files and its agents write there", c.Worktree.Path, why)
						}
					}
				case "on-create":
					c.Worktree.OnCreate, err = d.str(v, "worktree.on-create")
				case "on-remove":
					c.Worktree.OnRemove, err = d.str(v, "worktree.on-remove")
				default:
					err = d.ignore(k, "worktree")
				}
				return err
			})
		case "account":
			c.Account, err = d.str(v, "account")
			return err
		case "run":
			c.Run, err = d.str(v, "run")
			return err
		case "run-name":
			c.RunName, err = d.str(v, "run-name")
			c.RunName = strings.TrimSpace(c.RunName)
			return err
		case "icon":
			c.Icon, err = d.str(v, "icon")
			c.Icon = strings.TrimSpace(c.Icon)
			return err
		case "colour":
			c.Colour, err = d.str(v, "colour")
			c.Colour = strings.TrimSpace(c.Colour)
			return err
		case "accounts":
			c.Accounts, err = d.accounts(v)
			return err
		case "mcp":
			c.MCP, err = d.mcp(v)
			return err
		case "review":
			c.Review, err = d.review(v)
			return err
		case "actions":
			return nil
		case "tools":
			toolchains, err = d.toolchains(v)
			return err
		case "tool-updates":
			toolUpdates, err = d.toolUpdates(v)
			return err
		case "packages":
			packages, err = d.packages(v)
			return err
		case "frozen":
			frozen, err = d.frozen(v)
			return err
		case "frozen-packages":
			frozenPkgs, err = d.frozenPackages(v)
			return err
		}
		return d.ignore(k, "")
	})
	c.Sandbox.Toolchains, c.Sandbox.Packages, c.Sandbox.Frozen, c.Sandbox.FrozenPackages = toolchains, packages, frozen, frozenPkgs
	c.Sandbox.ToolUpdates = toolUpdates
	return c, err
}

func (d decoder) toolchains(n *yaml.Node) (map[string]string, error) {
	out := map[string]string{}
	err := d.pairs(n, "tools", func(key string, k, v *yaml.Node) error {
		if v.Kind != yaml.ScalarNode || strings.TrimSpace(v.Value) == "" {
			return d.errf(v, "tools.%s must be a version: latest, lts or one like 24, 24.11 or 24.11.1", key)
		}
		out[key] = strings.TrimSpace(v.Value)
		return nil
	})
	if len(out) == 0 {
		out = nil
	}
	return out, err
}

var checksumRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func (d decoder) frozen(n *yaml.Node) (map[string]core.FrozenTool, error) {
	out := map[string]core.FrozenTool{}
	err := d.pairs(n, "frozen", func(name string, k, v *yaml.Node) error {
		at := "frozen." + name
		if v.Kind != yaml.MappingNode {
			return d.errf(v, "%s must be a tool's frozen files: for, version and files", at)
		}
		var ft core.FrozenTool
		err := d.pairs(v, at, func(key string, k, v *yaml.Node) (err error) {
			switch key {
			case "for":
				ft.For, err = d.str(v, at+".for")
			case "version":
				ft.Version, err = d.str(v, at+".version")
			case "backend":
				ft.Backend, err = d.str(v, at+".backend")
			case "own":
				ft.Own, err = d.ownTool(v, at+".own")
			case "graph":
				ft.Graph, err = d.frozenGraph(v, at+".graph")
			case "go-mod":
				ft.GoMod, err = d.frozenGoMod(v, at+".go-mod")
			case "files":
				ft.Files = map[string]core.FrozenFile{}
				err = d.pairs(v, at+".files", func(platform string, k, v *yaml.Node) error {
					fat := at + ".files." + platform
					if v.Kind != yaml.MappingNode {
						return d.errf(v, "%s must have url and checksum", fat)
					}
					var f core.FrozenFile
					if err := d.pairs(v, fat, func(key string, k, v *yaml.Node) (err error) {
						switch key {
						case "url":
							f.URL, err = d.str(v, fat+".url")
						case "checksum":
							f.Checksum, err = d.str(v, fat+".checksum")
						default:
							err = d.ignore(k, fat)
						}
						return err
					}); err != nil {
						return err
					}
					if why := HTTPSProblem(f.URL); why != "" {
						return d.refusef(v, "%s.url %s", fat, why)
					}
					if !checksumRe.MatchString(f.Checksum) {
						return d.errf(v, "%s.checksum must be sha256: and 64 hex digits", fat)
					}
					ft.Files[platform] = f
					return nil
				})
			default:
				err = d.ignore(k, at)
			}
			return err
		})
		if err != nil {
			return err
		}
		if ft.Version == "" {
			return d.errf(v, "%s has no version", at)
		}
		if why := tools.Unwritable(name, tools.FromFrozen(ft)); why != "" {
			return d.refusef(v, "%s's %s: bento never writes it for mise", at, why)
		}
		out[name] = ft
		return nil
	})
	if len(out) == 0 {
		out = nil
	}
	return out, err
}

func (d decoder) frozenGraph(n *yaml.Node, at string) (*core.FrozenGraph, error) {
	if n.Kind != yaml.MappingNode {
		return nil, d.errf(n, "%s must have digest, manifest and lock", at)
	}
	var g core.FrozenGraph
	err := d.pairs(n, at, func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "digest":
			g.Digest, err = d.str(v, at+".digest")
		case "manifest":
			g.Manifest, err = d.str(v, at+".manifest")
		case "lock":
			g.Lock, err = d.str(v, at+".lock")
		case "script":
			g.Script, err = d.str(v, at+".script")
		case "needs":
			if v.Kind != yaml.SequenceNode {
				return d.errf(v, "%s.needs must be a list of {command, range, for}", at)
			}
			for _, item := range v.Content {
				var n core.FrozenNeed
				if err := d.pairs(item, at+".needs", func(key string, k, v *yaml.Node) (err error) {
					switch key {
					case "command":
						n.Command, err = d.str(v, at+".needs.command")
					case "range":
						n.Range, err = d.str(v, at+".needs.range")
					case "for":
						n.For, err = d.str(v, at+".needs.for")
					default:
						err = d.ignore(k, at+".needs")
					}
					return err
				}); err != nil {
					return err
				}
				g.Needs = append(g.Needs, n)
			}
		default:
			err = d.ignore(k, at)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if !checksumRe.MatchString(g.Digest) {
		return nil, d.errf(n, "%s.digest must be sha256: and 64 hex digits", at)
	}
	if g.Manifest == "" || g.Lock == "" {
		return nil, d.errf(n, "%s needs its manifest and its lock: the digest is over them", at)
	}
	return &g, nil
}

var h1Re = regexp.MustCompile(`^h1:[A-Za-z0-9+/]{43}=$`)

func (d decoder) frozenGoMod(n *yaml.Node, at string) (*core.FrozenGoMod, error) {
	if n.Kind != yaml.MappingNode {
		return nil, d.errf(n, "%s must have module, sum and mod-sum", at)
	}
	var g core.FrozenGoMod
	err := d.pairs(n, at, func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "module":
			g.Module, err = d.str(v, at+".module")
		case "sum":
			g.Sum, err = d.str(v, at+".sum")
		case "mod-sum":
			g.ModSum, err = d.str(v, at+".mod-sum")
		case "go-sum":
			g.GoSum, err = d.str(v, at+".go-sum")
		case "go":
			g.Go, err = d.str(v, at+".go")
		default:
			err = d.ignore(k, at)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if g.Module == "" {
		return nil, d.errf(n, "%s has no module", at)
	}
	if !h1Re.MatchString(g.Sum) {
		return nil, d.errf(n, "%s.sum must be h1: and a sum, as Go's checksum database keeps it", at)
	}
	if !h1Re.MatchString(g.ModSum) {
		return nil, d.errf(n, "%s.mod-sum must be h1: and a sum, as Go's checksum database keeps it", at)
	}
	return &g, nil
}

func (d decoder) toolUpdates(n *yaml.Node) (map[string]string, error) {
	out := map[string]string{}
	err := d.pairs(n, "tool-updates", func(key string, k, v *yaml.Node) error {
		mode := strings.TrimSpace(v.Value)
		if v.Kind != yaml.ScalarNode || mode != core.ToolUpdatesAfterWait && mode != core.ToolUpdatesAtOnce {
			return d.errf(v, "tool-updates.%s must be %s or %s; leave it out to be asked before each update", key, core.ToolUpdatesAfterWait, core.ToolUpdatesAtOnce)
		}
		out[key] = mode
		return nil
	})
	if len(out) == 0 {
		out = nil
	}
	return out, err
}

var snapshotRe = regexp.MustCompile(`^\d{8}T\d{6}Z$`)

var shaRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (d decoder) frozenPackages(n *yaml.Node) (*core.FrozenPackages, error) {
	fp := core.FrozenPackages{Packages: map[string]core.FrozenPackage{}}
	err := d.pairs(n, "frozen-packages", func(key string, k, v *yaml.Node) (err error) {
		if key == "snapshot" {
			if fp.Snapshot, err = d.str(v, "frozen-packages.snapshot"); err == nil && !snapshotRe.MatchString(fp.Snapshot) {
				err = d.errf(v, "frozen-packages.snapshot is a date of snapshot.debian.org, like 20261104T000000Z")
			}
			return err
		}
		at := "frozen-packages." + key
		if !packageRe.MatchString(key) || strings.Contains(key, "=") {
			return d.errf(k, "%s isn't an apt package's name", at)
		}
		var p core.FrozenPackage
		err = d.pairs(v, at, func(field string, k, v *yaml.Node) (err error) {
			switch field {
			case "version":
				p.Version, err = d.str(v, at+".version")
			case "sha256":
				p.SHA256 = map[string]string{}
				err = d.pairs(v, at+".sha256", func(arch string, k, v *yaml.Node) error {
					sum, err := d.str(v, at+".sha256."+arch)
					if err == nil && !shaRe.MatchString(sum) {
						err = d.errf(v, "%s.sha256.%s must be 64 hex digits", at, arch)
					}
					p.SHA256[arch] = sum
					return err
				})
			default:
				err = d.ignore(k, at)
			}
			return err
		})
		if err == nil && (p.Version == "" || len(p.SHA256) == 0) {
			err = d.errf(v, "%s needs its version and sha256", at)
		}
		fp.Packages[key] = p
		return err
	})
	if err == nil && fp.Snapshot == "" {
		err = d.errf(n, "frozen-packages.snapshot says the archive's date")
	}
	return &fp, err
}

func (d decoder) ownTool(n *yaml.Node, at string) (*core.OwnTool, error) {
	var o core.OwnTool
	err := d.pairs(n, at, func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "source":
			o.Source, err = d.str(v, at+".source")
		case "bin":
			o.Bin, err = d.str(v, at+".bin")
		case "bin-path":
			if o.BinPath, err = d.str(v, at+".bin-path"); err == nil && !insideFolder(o.BinPath) {
				err = d.errf(v, "%s.bin-path must be a folder inside the tool's, like bin or google-cloud-sdk/bin", at)
			}
		case "strip":
			o.Strip, err = d.integer(v, at+".strip")
		case "sign-in":
			o.SignIn, err = d.str(v, at+".sign-in")
		case "header":
			o.Header, err = d.str(v, at+".header")
		case "version-list-url":
			if o.VersionList, err = d.str(v, at+".version-list-url"); err == nil {
				if why := HTTPSProblem(o.VersionList); why != "" {
					err = d.refusef(v, "%s.version-list-url %s", at, why)
				}
			}
		case "version-regex":
			if o.VersionRegex, err = d.str(v, at+".version-regex"); err == nil {
				if _, rerr := regexp.Compile(o.VersionRegex); rerr != nil {
					err = d.errf(v, "%s.version-regex isn't a pattern: %v", at, rerr)
				}
			}
		case "version-json-path":
			o.VersionJSONPath, err = d.str(v, at+".version-json-path")
		case "also-at":
			if o.AlsoAt, err = d.str(v, at+".also-at"); err == nil && o.AlsoAt != "" && !alsoAtRe.MatchString(o.AlsoAt) || strings.Contains(o.AlsoAt, "..") {
				err = d.errf(v, "%s.also-at must be a full path of letters, digits and . _ - + /, like /usr/local/bin/agent-browser", at)
			}
			if err == nil && (o.AlsoAt == "/opt/bento" || strings.HasPrefix(o.AlsoAt, "/opt/bento/")) {
				err = d.errf(v, "%s.also-at can't be in /opt/bento, bento's own folder", at)
			}
		default:
			err = d.ignore(k, at)
		}
		return err
	})
	if err == nil && o.Source == "" {
		err = d.errf(n, "%s.source says where the tool comes from", at)
	}
	if err == nil && !strings.HasPrefix(o.Source, "github:") && !strings.HasPrefix(o.Source, "https://") {
		err = d.refusef(n, "%s.source is github:owner/repo or an https:// address", at)
	}
	if err == nil && strings.HasPrefix(o.Source, "https://") {
		if why := HTTPSProblem(o.Source); why != "" {
			err = d.refusef(n, "%s.source %s", at, why)
		}
	}
	if err == nil && o.VersionList != "" && (o.VersionRegex == "") == (o.VersionJSONPath == "") {
		err = d.errf(n, "%s.version-list-url is read with a version-regex or a version-json-path, one of them", at)
	}
	if err == nil && o.Bin != "" && strings.ContainsAny(o.Bin, "/ ") {
		err = d.errf(n, "%s.bin is a command's name, without a folder or spaces", at)
	}
	return &o, err
}

var alsoAtRe = regexp.MustCompile(`^/[A-Za-z0-9._+/-]+$`)

func insideFolder(p string) bool {
	if p == "" {
		return true
	}
	if strings.HasPrefix(p, "/") {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

var packageRe = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*(=[A-Za-z0-9.+~:-]+)?$`)

func (d decoder) packages(n *yaml.Node) ([]string, error) {
	list, err := d.strings(n, "packages")
	if err != nil {
		return nil, err
	}
	for i, p := range list {
		if !packageRe.MatchString(p) {
			at := n
			if n.Kind == yaml.SequenceNode && i < len(n.Content) {
				at = n.Content[i]
			}
			return nil, d.errf(at, "packages: %q isn't an apt package's name", p)
		}
	}
	return list, nil
}

var (
	typeWords        = map[string]core.SandboxType{"none": core.SandboxNone, "mac": core.SandboxMac, "docker": core.SandboxDocker, "vm": core.SandboxVM}
	typeReadWords    = map[string]core.SandboxType{"none": core.SandboxNone, "mac": core.SandboxMac, "native": core.SandboxMac, "docker": core.SandboxDocker, "vm": core.SandboxVM}
	netWords         = map[string]core.NetworkMode{"open": core.NetOpen, "no-local": core.NetNoLocal, "host": core.NetHost, "listed": core.NetListed}
	internetWords    = map[string]core.NetInternet{"every-port": core.InternetEveryPort, "https": core.InternetHTTPS, "listed-addresses": core.InternetListed}
	netInternetOrder = []string{"listed-addresses", "https", "every-port"}
	editsWords       = map[string]core.EditsMode{"ask": core.EditsAsk, "allow": core.EditsAllow}
	gitWords         = map[string]core.GitLevel{"read-only": core.GitReadOnly, "hidden": core.GitHidden, "commit": core.GitCommit}
	othersWords      = map[string]core.WorktreesMode{"hidden": core.WorktreesHidden, "read": core.WorktreesRead, "write": core.WorktreesWrite}
	homeWords        = map[string]core.HomeMode{"live": core.HomeLive, "none": core.HomeNone, "shared": core.HomeShared}
	skillsWords      = map[string]core.SkillsMode{"off": core.SkillsOff, "read": core.SkillsRead, "write": core.SkillsWrite}
	dockerWords      = map[string]core.DockerAccess{"none": core.DockerNone, "socket": core.DockerSocket}
	toolsWords       = map[string]core.ToolsScope{"space": core.ToolsSpace, "all": core.ToolsAll, "off": core.ToolsOff}
	cacheWords       = map[string]core.CacheStrategy{"fresh": core.CacheFresh, "gomac": core.CacheGoMac, "mac-read": core.CacheMacRead, "copy": core.CacheCopy, "shared": core.CacheShared, "mac": core.CacheMac}
	deliverWords     = map[string]core.SecretDelivery{"agent": core.DeliverAgent, "all": core.DeliverAll, "services": core.DeliverServices, "tools": core.DeliverTools}
)

var sandboxKeys = []string{"runs-in", "network", "except", "ports", "docker", "allow-sudo", "edits-and-commands", "git", "worktrees", "home", "skills", "tools", "other-spaces", "image", "agent", "env", "caches", "built-inside", "folders", "secrets", "setup", "services", "limits", "vm", "extras"}

func (d decoder) otherSpaces(n *yaml.Node) (core.OtherSpaces, error) {
	var o core.OtherSpaces
	err := d.pairs(n, "other-spaces", func(key string, k, v *yaml.Node) error {
		words, err := d.strings(v, "other-spaces."+key)
		if err != nil {
			return err
		}
		r, ok := core.ReachOf(words)
		if !ok {
			return d.errf(v, "other-spaces.%s is a list of know, see and read, not %q", key, strings.Join(words, ", "))
		}
		if key == core.OtherSpacesEvery {
			o.Every = r
			return nil
		}
		if strings.TrimSpace(key) == "" {
			return d.errf(k, "other-spaces: a space is named by its folder")
		}
		o = o.With(key, r)
		return nil
	})
	return o, err
}

func (d decoder) network(v *yaml.Node) (core.NetworkMode, error) {
	if v.Kind != yaml.MappingNode {
		return one(d, v, "network", netWords, "open", "no-local", "host", "listed")
	}
	var p core.NetParts
	seen := false
	err := d.pairs(v, "network", func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "internet":
			p.Internet, err = one(d, v, "network.internet", internetWords, netInternetOrder...)
			seen = true
		case "mac-ports":
			p.MacPorts, err = d.boolean(v, "network.mac-ports")
		case "local-network":
			p.Local, err = d.boolean(v, "network.local-network")
		default:
			return d.errf(k, "network has internet, mac-ports and local-network, not %q", key)
		}
		return err
	})
	if err != nil {
		return core.NetUnset, err
	}
	if !seen {
		return core.NetUnset, d.errf(v, "network names its internet: %s", strings.Join(netInternetOrder, ", "))
	}
	return p.Mode(), nil
}

func (d decoder) sandbox(n *yaml.Node) (core.Sandbox, error) {
	var sb core.Sandbox
	err := d.pairs(n, "sandbox", func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "runs-in":
			sb.Type, err = one(d, v, "runs-in", typeReadWords, "none", "native", "mac", "docker", "vm")
		case "allow-sudo":
			sb.AllowSudo, err = d.boolean(v, "allow-sudo")
		case "edits-and-commands":
			sb.Edits, err = one(d, v, "edits-and-commands", editsWords, "ask", "allow")
		case "network":
			sb.Network, err = d.network(v)
		case "except":
			sb.Except, err = d.except(v)
		case "ports":
			sb.Ports, err = d.ports(v)
		case "docker":
			sb.Docker, err = one(d, v, "docker", dockerWords, "none", "socket")
		case "git":
			sb.Git, err = one(d, v, "git", gitWords, "read-only", "hidden", "commit")
		case "worktrees":
			sb.Worktrees, err = one(d, v, "worktrees", othersWords, "hidden", "read", "write")
		case "home":
			sb.Home, err = one(d, v, "home", homeWords, "live", "none", "shared")
		case "skills":
			sb.Skills, err = one(d, v, "skills", skillsWords, "off", "read", "write")
		case "main-checkout":
		case "tools":
			sb.Tools, err = one(d, v, "tools", toolsWords, "space", "all", "off")
		case "other-spaces":
			sb.OtherSpaces, err = d.otherSpaces(v)
		case "image":
			sb.Image, err = d.image(v)
		case "agent":
			sb.Agent, err = d.str(v, "sandbox.agent")
		case "env":
			sb.Env, err = d.env(v)
		case "caches":
			sb.Caches, err = d.caches(v)
		case "built-inside":
			sb.Folders, err = d.strings(v, "built-inside")
		case "folders":
			sb.Mounts, err = d.folders(v)
		case "secrets":
			sb.Secrets, err = d.secrets(v)
		case "setup":
			sb.Setup, err = d.strings(v, "setup")
		case "services":
			sb.Services, err = d.services(v)
		case "limits":
			err = d.pairs(v, "limits", func(key string, k, v *yaml.Node) (err error) {
				switch key {
				case "memory-mb":
					sb.Limits.MemoryMB, err = d.integer(v, "limits.memory-mb")
				case "memory-percent":
					sb.Limits.MemoryPct, err = d.percent(v, "limits.memory-percent")
				case "cpus-percent":
					sb.Limits.CPUsPct, err = d.percent(v, "limits.cpus-percent")
				case "cpus":
					var s string
					if s, err = d.str(v, "limits.cpus"); err == nil {
						if sb.Limits.CPUs, err = strconv.ParseFloat(s, 64); err != nil {
							err = d.errf(v, "limits.cpus must be a number, not %q", s)
						}
					}
				default:
					err = d.ignore(k, "sandbox.limits")
				}
				return err
			})
		case "vm":
			sb.VM, err = d.vm(v)
		case "extras":
			sb.Extras, err = d.strings(v, "extras")
		default:
			err = d.ignore(k, "sandbox")
		}
		return err
	})
	if err != nil {
		return sb, err
	}
	if sb.On() {
		sb.Preset = "custom"
	}
	if err := core.CheckSandbox(sb); err != nil {
		return sb, d.errf(n, "%s", err.Error())
	}
	return sb, nil
}

var (
	throughWords = map[string]core.MCPThrough{"bento": core.ThroughBento, "agent": core.ThroughAgent}
	holdWords    = map[string]core.MCPHold{"yes": core.HoldYes, "no": core.HoldNo}
)

func (d decoder) mcp(n *yaml.Node) (core.MCPSettings, error) {
	var m core.MCPSettings
	kept := d.kept()
	var holds []core.MCPToolRule
	err := d.pairs(n, "mcp", func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "through":
			m.Through, err = one(d, v, "mcp.through", throughWords, "bento", "agent")
		case "hold-writes":
			var hold bool
			if hold, err = d.yesNo(v, "mcp.hold-writes"); err == nil {
				m.NoHold = !hold
				holds = append(holds, holdRules("", hold, kept, k.Line)...)
			}
		case groupKey(core.GroupReadOnly), groupKey(core.GroupNotMarked), groupKey(core.GroupDestructive):
			m.Rules = append(m.Rules, d.rule(v, core.MCPToolRule{Group: core.MCPGroup(key), Kept: kept}))
		case "servers":
			err = d.pairs(v, "mcp.servers", func(name string, k, v *yaml.Node) (err error) {
				var s core.MCPServerSetting
				what := "mcp.servers." + name
				if v.Kind == yaml.ScalarNode {
					s.Through, err = one(d, v, what, throughWords, "bento", "agent")
				} else {
					err = d.pairs(v, what, func(key string, k, v *yaml.Node) (err error) {
						switch key {
						case "through":
							s.Through, err = one(d, v, what+".through", throughWords, "bento", "agent")
						case "hold-writes":
							var hold bool
							if hold, err = d.yesNo(v, what+".hold-writes"); err == nil {
								s.Hold = core.HoldNo
								if hold {
									s.Hold = core.HoldYes
								}
								holds = append(holds, holdRules(name, hold, kept, k.Line)...)
							}
						case groupKey(core.GroupReadOnly), groupKey(core.GroupNotMarked), groupKey(core.GroupDestructive):
							m.Rules = append(m.Rules, d.rule(v, core.MCPToolRule{Server: name, Group: core.MCPGroup(key), Kept: kept}))
						case "tools":
							err = d.pairs(v, what+".tools", func(tool string, k, v *yaml.Node) error {
								m.Rules = append(m.Rules, d.rule(v, core.MCPToolRule{Server: name, Tool: tool, Kept: kept}))
								return nil
							})
						default:
							err = d.ignore(k, what)
						}
						return err
					})
				}
				if err == nil && s != (core.MCPServerSetting{}) {
					if m.Servers == nil {
						m.Servers = map[string]core.MCPServerSetting{}
					}
					m.Servers[name] = s
				}
				return err
			})
		default:
			err = d.ignore(k, "mcp")
		}
		return err
	})
	m.Rules = append(m.Rules, holds...)
	return m, err
}

func groupKey(g core.MCPGroup) string { return string(g) }

func (d decoder) kept() core.RuleKept {
	if filepath.Base(d.rel) == SharedName {
		return core.KeptProject
	}
	return core.KeptMine
}

func (d decoder) rule(v *yaml.Node, r core.MCPToolRule) core.MCPToolRule {
	r.Line = v.Line
	word := ""
	if v.Kind == yaml.ScalarNode {
		word = v.Value
	}
	if rule, ok := core.ParseMCPRule(word); ok && v.Kind == yaml.ScalarNode {
		r.Rule = rule
		return r
	}
	r.Rule, r.Raw = core.MCPRuleAsks, word
	r.Problem = "'" + word + "' isn't a rule: off, asks or runs"
	if v.Kind != yaml.ScalarNode {
		r.Problem = "a rule is one word: off, asks or runs"
	}
	return r
}

func holdRules(server string, hold bool, kept core.RuleKept, line int) []core.MCPToolRule {
	rule := core.MCPRuleRuns
	if hold {
		rule = core.MCPRuleAsks
	}
	var out []core.MCPToolRule
	for _, g := range []core.MCPGroup{core.GroupNotMarked, core.GroupDestructive} {
		out = append(out, core.MCPToolRule{Server: server, Group: g, Rule: rule, Kept: kept, Line: line, Hold: true})
	}
	return out
}

func (d decoder) yesNo(n *yaml.Node, what string) (bool, error) {
	s, err := d.str(n, what)
	if err != nil {
		return false, err
	}
	if s == "" {
		return false, d.errf(n, "%s is yes or no", what)
	}
	return d.boolean(n, what)
}

func (d decoder) except(n *yaml.Node) ([]core.NetException, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, d.errf(n, "except must be a list of addresses")
	}
	var out []core.NetException
	for _, e := range n.Content {
		if e.Kind == yaml.ScalarNode {
			out = append(out, core.NetException{Address: e.Value, Note: strings.TrimSpace(strings.TrimPrefix(e.LineComment, "#"))})
			continue
		}
		var x core.NetException
		err := d.pairs(e, "an exception", func(key string, k, v *yaml.Node) (err error) {
			switch key {
			case "address":
				x.Address, err = d.str(v, "address")
			case "note":
				x.Note, err = d.str(v, "note")
			default:
				err = d.ignore(k, "sandbox.except")
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

func (d decoder) ports(n *yaml.Node) ([]core.SandboxPort, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, d.errf(n, "ports must be a list")
	}
	var out []core.SandboxPort
	for _, e := range n.Content {
		var p core.SandboxPort
		var err error
		if e.Kind == yaml.ScalarNode {
			p.Port, err = d.integer(e, "a port")
		} else {
			err = d.pairs(e, "a port", func(key string, k, v *yaml.Node) (err error) {
				switch key {
				case "port":
					p.Port, err = d.integer(v, "port")
				case "name":
					p.Name, err = d.str(v, "name")
				case "keep":
					p.Keep, err = d.boolean(v, "keep")
				default:
					err = d.ignore(k, "sandbox.ports")
				}
				return err
			})
		}
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (d decoder) image(n *yaml.Node) (core.SandboxImage, error) {
	var im core.SandboxImage
	err := d.pairs(n, "image", func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "dockerfile":
			if im.Dockerfile, err = d.str(v, "image.dockerfile"); err == nil && im.Dockerfile != "" && !inRepository(im.Dockerfile) {
				err = d.refusef(v, "image.dockerfile is a file inside the repository, written from its top: %q isn't", im.Dockerfile)
			}
		case "context":
			if im.Context, err = d.str(v, "image.context"); err == nil && im.Context != "" && !inRepository(im.Context) {
				err = d.refusef(v, "image.context is a folder inside the repository, written from its top: %q isn't", im.Context)
			}
		case "tag":
			if im.Tag, err = d.str(v, "image.tag"); err == nil && bentoImage(im.Tag) {
				err = d.refusef(v, "image.tag can't be under bento/: those names are bento's own images")
			}
		case "user":
			im.User, err = d.str(v, "image.user")
		case "own-claude":
			im.OwnClaude, err = d.boolean(v, "image.own-claude")
		case "args":
			err = d.pairs(v, "image.args", func(name string, k, v *yaml.Node) error {
				if v.Kind == yaml.ScalarNode {
					im.Args = append(im.Args, core.KeyValue{Key: name, Value: v.Value})
					return nil
				}
				f := core.ImageFresh{Arg: name}
				err := d.pairs(v, "a build argument", func(key string, k, v *yaml.Node) (err error) {
					switch key {
					case "run":
						f.Run, err = d.str(v, "run")
					case "every":
						f.Every, err = d.str(v, "every")
					default:
						err = d.ignore(k, "sandbox.image.args."+name)
					}
					return err
				})
				if err == nil && strings.TrimSpace(f.Run) == "" {
					err = d.errf(v, "build argument %s needs a value or run", name)
				}
				im.Fresh = append(im.Fresh, f)
				return err
			})
		default:
			err = d.ignore(k, "sandbox.image")
		}
		return err
	})
	return im, err
}

func (d decoder) env(n *yaml.Node) ([]core.EnvVar, error) {
	var out []core.EnvVar
	err := d.pairs(n, "env", func(name string, k, v *yaml.Node) error {
		if err := d.variable(k, "sandbox.env", name); err != nil {
			return err
		}
		e := core.EnvVar{Name: name}
		if v.Kind == yaml.ScalarNode {
			e.Value = v.Value
			out = append(out, e)
			return nil
		}
		err := d.pairs(v, "a variable", func(key string, k, v *yaml.Node) (err error) {
			if key != "from-mac" {
				return d.ignore(k, "sandbox.env."+name)
			}
			e.FromMac, err = d.boolean(v, "from-mac")
			return err
		})
		out = append(out, e)
		return err
	})
	return out, err
}

func (d decoder) caches(n *yaml.Node) ([]core.CacheChoice, error) {
	var out []core.CacheChoice
	err := d.pairs(n, "caches", func(name string, k, v *yaml.Node) error {
		if !oneSegment(name) {
			return d.refusef(k, "sandbox.caches: %q isn't a cache's name: one word, without / or ..", name)
		}
		c := core.CacheChoice{Name: name}
		if v.Kind == yaml.ScalarNode {
			if v.Value == "off" {
				c.Off = true
			} else {
				var err error
				if c.Strategy, err = one(d, v, "cache "+name, cacheWords, "fresh", "gomac", "mac-read", "copy", "shared", "mac", "off"); err != nil {
					return err
				}
			}
			out = append(out, c)
			return nil
		}
		err := d.pairs(v, "cache "+name, func(key string, k, v *yaml.Node) (err error) {
			switch key {
			case "path":
				if c.Path, err = d.str(v, "path"); err == nil && slices.ContainsFunc(strings.Split(c.Path, "/"), core.LoadedFolder) {
					err = d.refusef(v, "sandbox.caches.%s.path %q is in a folder agents and tools load from: a cache there is one agents write", name, c.Path)
				}
			case "volume":
				c.Volume, err = d.str(v, "volume")
			case "start":
				c.Strategy, err = one(d, v, "start", cacheWords, "fresh", "gomac", "mac-read", "copy", "shared", "mac")
			case "off":
				c.Off, err = d.boolean(v, "off")
			case "env":
				err = d.pairs(v, "env", func(name string, k, v *yaml.Node) error {
					if err := d.variable(k, "sandbox.caches."+c.Name+".env", name); err != nil {
						return err
					}
					s, err := d.str(v, name)
					c.Env = append(c.Env, core.KeyValue{Key: name, Value: s})
					return err
				})
			default:
				err = d.ignore(k, "sandbox.caches."+name)
			}
			return err
		})
		out = append(out, c)
		return err
	})
	return out, err
}

func (d decoder) folders(n *yaml.Node) ([]core.SandboxMount, error) {
	var out []core.SandboxMount
	err := d.pairs(n, "folders", func(source string, k, v *yaml.Node) error {
		m := core.SandboxMount{Source: source}
		if v.Kind == yaml.ScalarNode {
			if v.Tag != "!!null" {
				m.Target = v.Value
			}
			if p := m.Problem(); p != "" {
				return d.errf(k, "sandbox.folders: %s", p)
			}
			out = append(out, m)
			return nil
		}
		if v.Kind == yaml.MappingNode && len(v.Content) == 0 {
			return d.refusef(v, "sandbox.folders: %s: {} says nothing: write where it shows inside (\"\" or ~ for the same place), or {at, read-only}", source)
		}
		err := d.pairs(v, "folder "+source, func(key string, k, v *yaml.Node) (err error) {
			switch key {
			case "at":
				m.Target, err = d.str(v, "at")
			case "read-only":
				m.ReadOnly, err = d.boolean(v, "read-only")
			default:
				err = d.ignore(k, "sandbox.folders."+source)
			}
			return err
		})
		if p := m.Problem(); err == nil && p != "" {
			err = d.errf(k, "sandbox.folders: %s", p)
		}
		out = append(out, m)
		return err
	})
	return out, err
}

func FolderProblem(source, text string) string {
	m := core.SandboxMount{Source: source}
	if n, err := ParseValue(text); err == nil && n != nil {
		switch n.Kind {
		case yaml.ScalarNode:
			if n.Tag != "!!null" {
				m.Target = n.Value
			}
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				if n.Content[i].Value == "at" {
					m.Target = n.Content[i+1].Value
				}
			}
		}
	}
	return m.Problem()
}

func (d decoder) secrets(n *yaml.Node) ([]core.Secret, error) {
	var out []core.Secret
	err := d.pairs(n, "secrets", func(name string, k, v *yaml.Node) error {
		if err := d.variable(k, "sandbox.secrets", name); err != nil {
			return err
		}
		s := core.Secret{Name: name}
		if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
			return d.refusef(v, "secret %s has no value: write the command whose output it is, or where it comes from (run, env, keychain, from-file)", name)
		}
		if v.Kind == yaml.ScalarNode {
			s.Sources = []core.SecretSource{{Kind: core.SourceCommand, Value: v.Value}}
			out = append(out, s)
			return nil
		}
		err := d.pairs(v, "secret "+name, func(key string, k, v *yaml.Node) (err error) {
			source := func(kind core.SecretSourceKind) error {
				val, err := d.str(v, key)
				s.Sources = append(s.Sources, core.SecretSource{Kind: kind, Value: val})
				return err
			}
			switch key {
			case "run":
				err = source(core.SourceCommand)
			case "env":
				if err = source(core.SourceEnv); err == nil {
					err = d.variable(v, "sandbox.secrets."+name+".env", s.Sources[len(s.Sources)-1].Value)
				}
			case "keychain":
				if err = source(core.SourceKeychain); err == nil {
					if p := s.Sources[len(s.Sources)-1].Value; padded(p) {
						err = d.refusef(v, "secret %s's keychain is an item's name with no space before or after it, not %q", name, p)
					}
				}
			case "from-file":
				if err = source(core.SourceFile); err == nil {
					if why := macPathProblem(s.Sources[len(s.Sources)-1].Value); why != "" {
						err = d.refusef(v, "secret %s's from-file %s", name, why)
					}
				}
			case "file":
				s.Delivery = core.DeliverFile
				s.Path, err = d.str(v, "file")
			case "for":
				s.Delivery, err = one(d, v, "for", deliverWords, "agent", "all", "services", "tools")
			case "required":
				s.Required, err = d.boolean(v, "required")
			case "signin":
				var on bool
				if on, err = d.boolean(v, "signin"); on {
					s.Group = core.SecretSignIn
				}
			case "then":
				s.Setup, err = d.str(v, "then")
			default:
				err = d.ignore(k, "sandbox.secrets."+name)
			}
			return err
		})
		if err == nil && len(s.Sources) == 0 {
			err = d.errf(v, "secret %s has nowhere to come from (run, env, keychain, from-file)", name)
		}
		out = append(out, s)
		return err
	})
	return out, err
}

func (d decoder) services(n *yaml.Node) ([]core.Service, error) {
	var out []core.Service
	err := d.pairs(n, "services", func(name string, k, v *yaml.Node) error {
		s := core.Service{Name: name}
		if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
			return d.refusef(v, "service %s has no value: write its command, or run:", name)
		}
		if v.Kind == yaml.ScalarNode {
			s.Command = v.Value
			out = append(out, s)
			return nil
		}
		err := d.pairs(v, "service "+name, func(key string, k, v *yaml.Node) (err error) {
			switch key {
			case "run":
				s.Command, err = d.str(v, "run")
			case "health":
				s.Health, err = d.str(v, "health")
			case "secrets":
				s.Secrets, err = d.strings(v, "secrets")
			default:
				err = d.ignore(k, "sandbox.services."+name)
			}
			return err
		})
		if err == nil && strings.TrimSpace(s.Command) == "" {
			err = d.errf(v, "service %s needs run", name)
		}
		out = append(out, s)
		return err
	})
	return out, err
}

func (d decoder) vm(n *yaml.Node) (core.SandboxVMSettings, error) {
	var vm core.SandboxVMSettings
	err := d.pairs(n, "vm", func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "cpus":
			if v.Value == "max" {
				vm.CPUs = core.VMCPUsMax
				return nil
			}
			vm.CPUs, err = d.integer(v, "vm.cpus")
		case "memory-gb":
			vm.MemoryGB, err = d.integer(v, "vm.memory-gb")
		case "disk-gb":
			vm.DiskGB, err = d.integer(v, "vm.disk-gb")
		case "stop-after-min":
			vm.StopAfterMin, err = d.integer(v, "vm.stop-after-min")
		default:
			err = d.ignore(k, "sandbox.vm")
		}
		return err
	})
	return vm, err
}

var (
	kindWords = map[string]core.AccountKind{"plan": core.AccountPlan, "api-key": core.AccountAPIKey, "gateway": core.AccountGateway}
	keyWays   = []string{"script", "env", "file", "terminal"}
)

func (d decoder) accounts(n *yaml.Node) ([]core.Account, error) {
	var out []core.Account
	err := d.pairs(n, "accounts", func(name string, k, v *yaml.Node) error {
		what := "account " + name
		a := core.Account{Name: name, Agent: core.AgentClaude, Kind: core.AccountPlan}
		err := d.pairs(v, what, func(key string, k, v *yaml.Node) (err error) {
			switch key {
			case "for":
				var s string
				if s, err = d.str(v, what+".for"); err == nil && strings.TrimSpace(s) != "" {
					a.Agent = core.AgentKind(strings.TrimSpace(s))
				}
			case "kind":
				a.Kind, err = one(d, v, what+".kind", kindWords, "plan", "api-key", "gateway")
			case "key":
				err = d.accountKey(v, what, &a)
			case "gateway":
				err = d.pairs(v, what+".gateway", func(key string, k, v *yaml.Node) (err error) {
					if key == "models" {
						a.Gateway.Models, err = d.gatewayModels(v, what+".gateway.models")
						return err
					}
					if v.Kind == yaml.MappingNode && (key == "fable" || key == "opus" || key == "sonnet" || key == "haiku") {
						var m []core.GatewayPick
						if m, err = d.gatewayModels(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{v}}, what+".gateway."+key); err != nil {
							return err
						}
						v = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: m[0].ID}
						if m[0].Context > 0 {
							if a.Gateway.Windows == nil {
								a.Gateway.Windows = map[string]int{}
							}
							a.Gateway.Windows[m[0].ID] = m[0].Context
						}
					}
					var s string
					if s, err = d.str(v, what+".gateway."+key); err != nil {
						return err
					}
					switch key {
					case "url":
						a.Gateway.URL = s
						if why := core.GatewayURLProblem(s); why != "" {
							return d.refusef(v, "%s.gateway.url: %s", what, why)
						}
					case "fable":
						a.Gateway.Fable = s
					case "opus":
						a.Gateway.Opus = s
					case "sonnet":
						a.Gateway.Sonnet = s
					case "haiku":
						a.Gateway.Haiku = s
					case "model":
						a.Gateway.Model = s
					default:
						return d.ignore(k, "accounts."+name+".gateway")
					}
					return nil
				})
			case "gets":
				err = d.pairs(v, what+".gets", func(name string, k, v *yaml.Node) error {
					if err := d.variable(k, what+".gets", name); err != nil {
						return err
					}
					s, err := d.str(v, what+".gets."+name)
					a.Gets = append(a.Gets, core.KeyValue{Key: name, Value: s})
					return err
				})
			default:
				err = d.ignore(k, "accounts."+name)
			}
			return err
		})
		if err != nil {
			return err
		}
		if a.Way == "" && a.SignsInItself() {
			a.Way = core.WayBrowser
		}
		if a.Way == "" {
			return d.errf(k, "account %s has no key: give it key: with %s", name, strings.Join(keyWays, ", "))
		}
		out = append(out, a)
		return nil
	})
	return out, err
}

func (d decoder) accountKey(n *yaml.Node, what string, a *core.Account) error {
	if n.Kind == yaml.ScalarNode {
		s, err := d.str(n, what+".key")
		a.Way, a.Value = core.WayScript, s
		return err
	}
	return d.pairs(n, what+".key", func(key string, k, v *yaml.Node) (err error) {
		set := func(w core.AccountWay) error {
			if a.Way != "" {
				return d.errf(k, "%s.key has one way to the key, not %s and %s", what, a.Way, w)
			}
			a.Way = w
			if w == core.WayTerminal {
				var on bool
				if on, err = d.boolean(v, what+".key.terminal"); err == nil && !on {
					a.Way = ""
				}
				return err
			}
			if a.Value, err = d.str(v, what+".key."+key); err == nil && w == core.WayEnv {
				err = d.variable(v, what+".key.env", a.Value)
			}
			if err == nil && w == core.WayFile {
				if why := macPathProblem(a.Value); why != "" {
					err = d.refusef(v, "%s.key.file %s", what, why)
				}
			}
			return err
		}
		switch key {
		case "script":
			err = set(core.WayScript)
		case "env":
			err = set(core.WayEnv)
		case "file":
			err = set(core.WayFile)
		case "terminal":
			err = set(core.WayTerminal)
		case "as":
			var s string
			if s, err = d.str(v, what+".key.as"); err == nil {
				switch s {
				case "variable":
					a.Handover = core.HandoverVariable
				case "asked", "":
					a.Handover = core.HandoverAsked
				default:
					err = d.errf(v, "%s.key.as is asked or variable, not %q", what, s)
				}
			}
		case "variable":
			if a.KeyVar, err = d.str(v, what+".key.variable"); err == nil && a.KeyVar != "" {
				err = d.variable(v, what+".key.variable", a.KeyVar)
			}
		case "keep":
			var s string
			if s, err = d.str(v, what+".key.keep"); err == nil {
				if s == "until-quit" {
					a.Keep = core.KeepUntilQuit
				} else {
					a.Keep, err = d.integer(v, what+".key.keep")
				}
			}
		case "token", "paste", "browser":
			err = d.errf(k, "a key is never written in a file: give %s.key a script, env or file", what)
		default:
			err = d.ignore(k, "accounts."+strings.TrimPrefix(what, "account ")+".key")
		}
		return err
	})
}

func (d decoder) gatewayModels(n *yaml.Node, what string) ([]core.GatewayPick, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, d.errf(n, "%s must be a list", what)
	}
	var out []core.GatewayPick
	for _, e := range n.Content {
		if e.Kind == yaml.ScalarNode {
			s, err := d.str(e, what)
			if err != nil {
				return nil, err
			}
			out = append(out, core.GatewayPick{ID: strings.TrimSpace(s)})
			continue
		}
		var m core.GatewayPick
		err := d.pairs(e, what, func(key string, k, v *yaml.Node) (err error) {
			switch key {
			case "model":
				m.ID, err = d.str(v, what+".model")
				m.ID = strings.TrimSpace(m.ID)
			case "context":
				m.Context, err = d.integer(v, what+".context")
			default:
				return d.ignore(k, what)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}
