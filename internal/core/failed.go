package core

import (
	"fmt"
	"strings"
)

type FailedRow struct {
	Item         ApprovalItem
	N, Of        int
	Done, NotRun []string
}

func (c ApprovalCard) Failed() (FailedRow, bool) {
	var f FailedRow
	found := false
	for _, it := range c.Items {
		if !found && it.Result == ResultFailed {
			f.Item, f.N, found = it, c.StepNumber(it.ID), true
		}
	}
	if !found {
		return FailedRow{}, false
	}
	f.Of = c.ShipSteps()
	for _, it := range c.Items {
		name := it.CallerRef() + " " + it.Title
		switch it.Result {
		case ResultDone:
			f.Done = append(f.Done, name)
		case ResultNotRun, ResultPending, ResultInterrupted, ResultCancelled:
			f.NotRun = append(f.NotRun, name)
		}
	}
	return f, true
}

func (c ApprovalCard) FailedWords() (string, bool) {
	f, ok := c.Failed()
	if !ok {
		return "", false
	}
	what := "Row"
	if c.IsShip() {
		what = "Step"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %d of %d failed (%s %s): %s", what, f.N, f.Of, f.Item.CallerRef(), f.Item.Title, strings.TrimSuffix(f.Item.Error, "."))
	b.WriteString(".")
	if f.Item.FailFacts != "" {
		b.WriteString(" What bento knows: " + strings.TrimSuffix(f.Item.FailFacts, ".") + ".")
	}
	if len(f.Done) > 0 {
		b.WriteString(" Done, and stays done: " + strings.Join(f.Done, "; ") + ".")
	} else {
		b.WriteString(" Nothing before it ran.")
	}
	if len(f.NotRun) > 0 {
		b.WriteString(" Not run: " + strings.Join(f.NotRun, "; ") + ".")
	}
	if f.Item.NoRetry {
		b.WriteString(" Retry From Here would fail the same way: " + strings.TrimSuffix(cmpOr(f.Item.RetryWhy, "the facts it was approved with have not changed"), ".") + ".")
	} else {
		b.WriteString(" The user can Retry From Here on the card, which helps once the cause is gone.")
	}
	if f.Item.StageAgain != "" {
		b.WriteString(" To correct it: " + strings.TrimSuffix(f.Item.StageAgain, ".") + ".")
	}
	b.WriteString(" If you can fix it, stage a corrected card for what is left (not what is done) and call request_approval; else tell the user why it failed and what they can do.")
	return b.String(), true
}
