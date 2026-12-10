package remenv

import (
	"path"
	"strings"
	"time"
)

const (
	FolderTitle = "Keep source code in"
	FolderTry   = "bento tries a sandbox there first, in a scratch folder · nothing stays"
)

type FolderLook struct {
	Path, Nearest    string
	NotDir, Writable bool
	Owner            string
	Free             int64
}

type FolderCheck struct {
	Dir      string
	Checking bool
	Look     FolderLook
	Failed   string
	Done     bool
}

const FolderCheckAfter = 500 * time.Millisecond

const FolderLowFree = 5 << 30

type FolderStand struct {
	Problem  string
	Checking string
	Free     string
	Low      bool
	Note     string
	Waits    string
}

func StandOf(dir, account, remEnv string, homeFree int64, c FolderCheck) FolderStand {
	if why := SandboxDirProblem(dir); why != "" {
		return FolderStand{Problem: why, Waits: "Step 3 has no folder bento can use: " + why}
	}
	who := account
	if who == "" {
		who = "The account"
	}
	inHome := strings.HasPrefix(dir, "~/")
	if !SameDir(c.Dir, dir) || (!c.Done && !c.Checking) {
		c = FolderCheck{}
	}
	switch {
	case c.Done && c.Failed != "":
		return FolderStand{Note: "Couldn't check " + dir + " on " + remEnv + ": " + strings.TrimSuffix(c.Failed, ".") + ". Step 3 tries it."}
	case c.Done:
		if why := refusal(dir, who, remEnv, c.Look); why != "" {
			return FolderStand{Problem: why, Waits: "Step 3 needs a folder " + whoCan(account) + " can write"}
		}
		return freeStand(c.Look.Free)
	case inHome:
		return freeStand(homeFree)
	}
	return FolderStand{Checking: "Checking " + dir + " on " + remEnv + "…", Waits: "bento is checking " + dir + " on " + remEnv + " for step 3"}
}

func whoCan(account string) string {
	if account == "" {
		return "the account"
	}
	return account
}

func freeStand(free int64) FolderStand {
	switch {
	case free <= 0:
		return FolderStand{}
	case free < FolderLowFree:
		return FolderStand{Free: "only " + GB(free) + " free there", Low: true}
	}
	return FolderStand{Free: Room(free) + " free there"}
}

func Room(b int64) string {
	if b >= 1000<<30 {
		tenths := (b*10 + (1 << 39)) >> 40
		return itoa(int(tenths/10)) + "." + itoa(int(tenths%10)) + " TB"
	}
	return GB(b)
}

func refusal(dir, who, remEnv string, l FolderLook) string {
	whose := ""
	if l.Owner != "" && l.Owner != who {
		whose = ": it is " + l.Owner + "'s"
	}
	advice := " Pick a folder under ~ or one " + who + " owns."
	made := l.Nearest != "" && path.Clean(l.Nearest) != path.Clean(l.Path)
	switch {
	case l.NotDir && made:
		return who + " can't make " + dir + " on " + remEnv + ": " + l.Nearest + " is a file." + advice
	case l.NotDir:
		return dir + " on " + remEnv + " is a file, not a folder."
	case l.Writable:
		return ""
	case made:
		why := ""
		if whose != "" {
			why = ": " + l.Nearest + " is " + l.Owner + "'s"
		}
		return who + " can't make " + dir + " on " + remEnv + why + "." + advice
	}
	return who + " can't write in " + dir + " on " + remEnv + whose + "." + advice
}

func FolderExample(dir, repo, branch string) (clone, worktree string) {
	if repo == "" {
		repo = "shop"
	}
	clone = path.Join(strings.TrimSuffix(dir, "/"), repo)
	if strings.HasPrefix(dir, "~/") {
		clone = "~/" + strings.TrimPrefix(path.Join("/", strings.TrimPrefix(dir, "~/"), repo), "/")
	}
	return clone, clone + "." + branch
}

func (c Choice) DirOf() string {
	if c.SandboxDir == "" {
		return DefaultSandboxDir
	}
	return c.SandboxDir
}

func Under(p, dir string) bool {
	p, dir = strings.TrimSuffix(p, "/"), strings.TrimSuffix(dir, "/")
	return p == dir || strings.HasPrefix(p, dir+"/")
}

type FolderChange struct {
	Dir     string
	Running bool
	Failed  string
	Ran     []ProbeStep
}

func StillIn(dir, home string, worktrees []string) map[string][]string {
	out := map[string][]string{}
	for _, wt := range worktrees {
		parent := TildeOf(home, path.Dir(strings.TrimSuffix(wt, "/")))
		if parent == "." || parent == "/" || SameDir(parent, TildeOf(home, AbsOf(home, dir))) {
			continue
		}
		out[parent] = append(out[parent], wt)
	}
	return out
}

func TildeOf(home, p string) string {
	if rest, ok := strings.CutPrefix(p, strings.TrimSuffix(home, "/")+"/"); ok && home != "" {
		return "~/" + rest
	}
	return p
}

func AbsOf(home, dir string) string {
	if rest, ok := strings.CutPrefix(dir, "~/"); ok && home != "" {
		return path.Join(home, rest)
	}
	return path.Clean(dir)
}

var folderTroubles = []string{"ermission denied", "No such file or directory", "Read-only file system", "No space left on device", "Not a directory"}

func FolderTrouble(sentence, dir, remEnv string) string {
	for _, t := range folderTroubles {
		if strings.Contains(sentence, t) {
			return strings.TrimSuffix(sentence, ".") + ". Source code on " + remEnv + " is kept in " + dir + ": Settings › Remote Environments › " + remEnv + " › Source code › Change… picks another folder."
		}
	}
	return sentence
}
