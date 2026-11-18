package shipview

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/review"
)

type ShipSummary struct {
	Files, ToReview, Unread, Reviewed int
	Folded                            []ShipFolded
}

type ShipFolded struct {
	Rule review.Rule
	N    int
}

func (u *ShipView) shipSummaryOf(c *ShipCtx) ShipSummary { return ShipSummaryFrom(u.shipRead(c)) }

func ShipSummaryFrom(r *shipReadState) ShipSummary {
	s := ShipSummary{Files: r.total, ToReview: len(r.files), Unread: r.unread, Reviewed: r.reviewed}
	for _, rule := range review.Rules {
		if n := r.folded[rule]; n > 0 {
			s.Folded = append(s.Folded, ShipFolded{Rule: rule, N: n})
		}
	}
	return s
}

func (s ShipSummary) Line() string {
	parts := []string{counted(s.Files, "file", "files")}
	switch {
	case s.ToReview == 0:
		parts = append(parts, "nothing to review")
	case s.Reviewed == s.ToReview:
		parts = append(parts, Thousands(s.ToReview)+" to review, all reviewed")
	case s.Unread == 0:
		parts = append(parts, Thousands(s.ToReview)+" to review, all seen")
	default:
		parts = append(parts, Thousands(s.ToReview)+" to review, "+Thousands(s.Unread)+" unread")
	}
	if folded := s.foldedWords(); folded != "" {
		parts = append(parts, folded+", not expected")
	}
	return strings.Join(parts, " · ")
}

func (s ShipSummary) Sentence() string {
	var b strings.Builder
	b.WriteString(counted(s.Files, "file", "files") + " in the ship: ")
	switch {
	case s.ToReview == 0:
		b.WriteString("none to review")
	case s.Reviewed == s.ToReview:
		b.WriteString(Thousands(s.ToReview) + " to review, each of them marked ✓ Reviewed")
	case s.Unread == 0:
		b.WriteString(Thousands(s.ToReview) + " to review, each of them seen")
	default:
		b.WriteString(Thousands(s.ToReview) + " to review, " + counted(s.Unread, "of them has", "of them have") + " changes you haven't read")
	}
	if folded := s.foldedWords(); folded != "" {
		n := 0
		for _, f := range s.Folded {
			n += f.N
		}
		b.WriteString("; " + Thousands(n) + " under No review needed (" + folded + "), which you are not expected to read")
	}
	b.WriteString(".")
	return b.String()
}

func (s ShipSummary) foldedWords() string {
	words := make([]string, 0, len(s.Folded))
	for _, f := range s.Folded {
		one, many := foldedNoun(f.Rule)
		words = append(words, counted(f.N, one, many))
	}
	return strings.Join(words, ", ")
}

func foldedNoun(r review.Rule) (string, string) {
	switch r {
	case review.RuleIdentical:
		return "identical copy", "identical copies"
	case review.RuleLock:
		return "lock file", "lock files"
	case review.RuleMoved:
		return "moved unchanged", "moved unchanged"
	case review.RuleSymlink:
		return "symlink", "symlinks"
	case review.RuleBinary:
		return "binary file", "binary files"
	case review.RuleFixture:
		return "fixture", "fixtures"
	case review.RuleWhitespace:
		return "whitespace only", "whitespace only"
	case review.RuleDeleted:
		return "deleted file", "deleted files"
	}
	return string(r), string(r)
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return Thousands(n) + " " + many
}

func Thousands(n int) string {
	s := strconv.Itoa(n)
	if n < 0 || len(s) <= 3 {
		return s
	}
	var b strings.Builder
	head := len(s) % 3
	if head > 0 {
		b.WriteString(s[:head])
	}
	for i := head; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
