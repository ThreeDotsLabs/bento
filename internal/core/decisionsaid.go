package core

import (
	"fmt"
	"strings"
)

func (c ApprovalCard) Told() bool { return c.Delivered || c.Typed }

func DecisionSaid(card ApprovalCard) string {
	switch {
	case card.State == CardRevising:
		return card.sentBackSaid()
	case card.ReadsFolders():
		return card.readSaid()
	case card.State == CardRejected:
		return "Discarded the card."
	}
	return card.approvedSaid(card.asApproved().ActionLabel())
}

func (c ApprovalCard) approvedSaid(button string) string {
	said := "Approved: " + button + "."
	if n, ok := strings.CutPrefix(button, "Approve"); ok {
		said = "Approved: " + strings.ToLower(strings.TrimSpace(n)) + "."
		if n == "" {
			said = "Approved."
		}
	}
	if n, of, ok := c.StoppedAt(); ok {
		return fmt.Sprintf("%s Cancelled at %d of %d.", said, n, of)
	}
	return said + c.failedSaid()
}

func (c ApprovalCard) failedSaid() string {
	failed, notRun, of := 0, 0, 0
	for _, it := range c.Items {
		if !it.Listed() {
			continue
		}
		switch it.Result {
		case ResultRejected:
			continue
		case ResultFailed:
			failed++
		case ResultNotRun:
			notRun++
		}
		of++
	}
	switch {
	case failed > 0:
		return fmt.Sprintf(" %d of %d failed.", failed, of)
	case notRun > 0:
		return fmt.Sprintf(" %d of %d not run.", notRun, of)
	}
	return ""
}

func (c ApprovalCard) asApproved() ApprovalCard {
	items := make([]ApprovalItem, len(c.Items))
	copy(items, c.Items)
	for i := range items {
		items[i].Result = ResultPending
	}
	c.Items = items
	return c
}

func (c ApprovalCard) readSaid() string {
	var allowed, unread []string
	for _, it := range c.Items {
		shown := strings.TrimRight(strings.TrimSpace(it.Param(FolderReadParamShown)), "/")
		switch {
		case shown == "":
		case c.State != CardRejected && it.Result != ResultRejected:
			allowed = append(allowed, shown)
		default:
			unread = append(unread, shown)
		}
	}
	switch {
	case len(allowed) > 0:
		return "Allowed: read " + foldersSaid(allowed) + "." + c.failedSaid()
	case len(unread) == 0:
		return "Not allowed: nothing is read."
	case len(unread) == 1:
		return "Not allowed: " + unread[0] + " stays unread."
	}
	return "Not allowed: " + foldersSaid(unread) + " stay unread."
}

func foldersSaid(folders []string) string {
	switch len(folders) {
	case 1:
		return folders[0]
	case 2:
		return folders[0] + " and " + folders[1]
	}
	return fmt.Sprintf("%s and %d more", folders[0], len(folders)-1)
}

func (c ApprovalCard) sentBackSaid() string {
	var on []string
	for _, it := range c.Items {
		if it.Suggestion != "" {
			on = append(on, "On "+it.Title+": "+it.Suggestion)
		}
	}
	said := "Sent back: " + c.Note
	if c.Note == "" {
		n := len(c.Threads) + len(on)
		said = fmt.Sprintf("Sent back with %d %s.", n, plural(n, "comment"))
	}
	return strings.Join(append([]string{said}, on...), "\n\n")
}
