package core

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	ParamConversation = "conversation"
	ParamWho          = "who"
	ParamFiles        = "files"
	ParamFilesWhy     = "files_why"
	ParamOpen         = "open"
	ParamOpenWhy      = "open_why"
	ParamUncommitted  = "uncommitted"
	ParamAt           = "at"
	ParamWorktreePath = "worktree_path"
)

func OpenFlipped(it ApprovalItem) bool {
	_, edited := it.Proposed[ParamOpen]
	return edited
}

func ContinueWentWords(agent, worktree string, goes bool) string {
	agent = cmpOr(agent, string(AgentClaude))
	if goes {
		return agent + " continues in " + worktree
	}
	return "A copy of " + agent + " continues in " + worktree
}

func ContinueBroughtWords(moved []string) string {
	const listed = 10
	switch n := len(moved); {
	case n == 0:
		return ""
	case n > listed:
		return " · brought " + strings.Join(moved[:listed], ", ") + fmt.Sprintf(" and %d more %s", n-listed, plural(n-listed, "file"))
	}
	return " · brought " + strings.Join(moved, ", ")
}

func ContinueWithWords(files int, goes bool) string {
	n := fmt.Sprintf("%d %s", files, plural(files, "file"))
	switch {
	case files == 0:
		return "with this conversation"
	case goes:
		return "with this conversation and its " + n
	}
	return "with this conversation and " + n
}

func DidntRunWords(worktree, why string, empty bool) (title, body string) {
	stays := worktree + " stays as it is; nothing moved."
	if empty {
		stays = worktree + " stays, empty; nothing moved."
	}
	return "The start in " + worktree + " didn't run", why + " " + stays
}

const (
	ConversationThis = "this"
	WhoMe            = "me"
	WhoCopy          = "copy"
)

func Continues(it ApprovalItem) bool { return it.Param(ParamConversation) == ConversationThis }

func ContinueGoes(it ApprovalItem) bool { return Continues(it) && it.Param(ParamWho) == WhoMe }

func ContinueGoesTo(card ApprovalCard, row ID) string {
	for _, it := range card.Items {
		if it.ID == row || it.Off || !ContinueGoes(it) {
			continue
		}
		switch it.Result {
		case ResultPending, ResultRunning, ResultDone:
			return strings.TrimSpace(it.Param("branch"))
		}
	}
	return ""
}

func ContinueFiles(it ApprovalItem) []string {
	var out []string
	_ = json.Unmarshal([]byte(it.Param(ParamFiles)), &out)
	return out
}

type UncommittedFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added,omitempty"`
	Deleted int    `json:"deleted,omitempty"`
	Note    string `json:"note,omitempty"`
}

func (f UncommittedFile) Words() string {
	counts := "+" + Thousands(f.Added) + " −" + Thousands(f.Deleted)
	switch {
	case f.Note == "":
		return f.Path + " (" + counts + ")"
	case f.Note == "new" && f.Added > 0:
		counts = "+" + Thousands(f.Added)
	case f.Note == "deleted" && f.Deleted > 0:
		counts = "−" + Thousands(f.Deleted)
	case f.Note == "new" || f.Note == "deleted" || f.Added == 0 && f.Deleted == 0:
		return f.Path + " (" + f.Note + ")"
	}
	return f.Path + " (" + f.Note + ", " + counts + ")"
}

func ContinueUncommitted(it ApprovalItem) []UncommittedFile {
	var out []UncommittedFile
	_ = json.Unmarshal([]byte(it.Param(ParamUncommitted)), &out)
	return out
}

func UncommittedList(worktree string, files []UncommittedFile) string {
	if len(files) == 0 {
		return worktree + " has no uncommitted files"
	}
	words := make([]string, len(files))
	for i, f := range files {
		words[i] = f.Words()
	}
	return worktree + "'s uncommitted files: " + strings.Join(words, ", ")
}

type ContinueWords struct {
	Agent                            string
	Goes                             bool
	GoesTo                           string
	Part                             string
	Worktree, Folder, Branch         string
	Existing                         bool
	From, FromFolder, FromBranch, At string
	Brought, Stayed                  []string
	Facts                            string
}

func ContinueMessage(w ContinueWords) string {
	note := ContinueNote(w)
	if part := strings.TrimSpace(w.Part); part != "" {
		return part + "\n\n" + note
	}
	return note
}

func ContinueNote(w ContinueWords) string {
	agent := cmpOr(w.Agent, string(AgentClaude))
	var b strings.Builder
	b.WriteString("bento: this conversation goes on in another worktree now. You are in " + w.Worktree)
	if w.Folder != "" {
		b.WriteString(", its folder " + w.Folder)
	}
	b.WriteString(", on branch " + cmpOr(w.Branch, w.Worktree))
	switch {
	case w.Existing:
		b.WriteString(", as it was: its commits and its uncommitted files are its own")
	case w.At != "":
		b.WriteString(", which starts from " + w.FromBranch + " at its last commit (" + w.At + ")")
	default:
		b.WriteString(", which starts from " + w.FromBranch + " at its last commit")
	}
	b.WriteString(".")
	if w.FromFolder != "" {
		b.WriteString(" Work only there: the paths earlier in this conversation are " + w.From + "'s folder (" + w.FromFolder + "), another checkout.")
	}
	switch {
	case len(w.Brought) > 0:
		b.WriteString("\nCame along from " + w.From + ", moved here and still uncommitted: " + strings.Join(w.Brought, ", ") + ".")
	default:
		b.WriteString("\nNothing uncommitted came along from " + w.From + ".")
	}
	if len(w.Stayed) > 0 {
		b.WriteString("\nStayed in " + w.From + ", uncommitted: " + strings.Join(w.Stayed, ", ") + ".")
	}
	switch {
	case w.Goes:
		b.WriteString("\n" + agent + " in " + w.From + " closes: this conversation goes on here only, as you.")
	case w.GoesTo != "":
		b.WriteString("\n" + agent + " in " + w.From + " goes on in " + w.GoesTo + " itself: your part is the one the user's message gives you; the rest of the work is its.")
	default:
		b.WriteString("\n" + agent + " in " + w.From + " stays there with the user: your part is the one the user's message gives you; the rest of the work is theirs.")
	}
	if facts := strings.TrimSpace(w.Facts); facts != "" {
		b.WriteString("\n\n" + facts)
	}
	return b.String()
}
