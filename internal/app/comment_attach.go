package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func hasAttachments(items []commentArg) bool {
	for _, it := range items {
		if len(it.Attachments) > 0 {
			return true
		}
		if it.Review != nil {
			for _, c := range it.Review.Comments {
				if len(c.Attachments) > 0 {
					return true
				}
			}
		}
	}
	return false
}

func (a *App) attachToPost(row *core.ApprovalItem, it commentArg, files gitPlace) error {
	if files.wt.ID == "" {
		return nil
	}
	dir := expandHome(a.Files, files.wt.Path)
	put := func(key string, named []string) error {
		if len(named) == 0 {
			return nil
		}
		paths, err := checkAttachments(a.Files, dir, named, a.forgeForSpace(files.sp.ID).CheckAttachment)
		if err != nil {
			return err
		}
		row.Params[key] = core.JoinAttachments(paths)
		row.Params[core.ParamAttachmentsIn] = string(files.wt.ID)
		row.Editable = append(row.Editable, key)
		return nil
	}
	if err := put(core.ParamAttachments, it.Attachments); err != nil {
		return err
	}
	if it.Review != nil {
		for i, c := range it.Review.Comments {
			if err := put(core.ReviewCommentKey(i, core.ParamAttachments), c.Attachments); err != nil {
				return fmt.Errorf("review comment %d: %w", i+1, err)
			}
		}
	}
	return nil
}

type postTexts struct {
	dir        string
	keys       []string
	files      map[string][]string
	card, item core.ID
	site       string
}

func (a *App) postTextsOf(it core.ApprovalItem) (postTexts, error) {
	pt := postTexts{files: map[string][]string{}, item: it.ID, site: it.PRWords().SiteName()}
	if card, ok := a.cardOfItem(it.ID); ok {
		pt.card = card.ID
		pt.site = a.rowSite(card, it).SiteName()
	}
	add := func(text, files string) {
		if paths := core.SplitAttachments(it.Param(files)); len(paths) > 0 {
			pt.keys = append(pt.keys, text)
			pt.files[text] = paths
		}
	}
	add("body", core.ParamAttachments)
	if it.Kind == core.KindReview {
		count, _ := strconv.Atoi(it.Param(core.ReviewParamComments))
		for i := range count {
			add(core.ReviewCommentKey(i, "body"), core.ReviewCommentKey(i, core.ParamAttachments))
		}
	}
	if len(pt.keys) == 0 {
		return pt, nil
	}
	dir, ok := a.worktreeDir(core.ID(it.Param(core.ParamAttachmentsIn)))
	if !ok {
		return pt, errors.New("the worktree the files are in is gone")
	}
	pt.dir = dir
	return pt, nil
}

func (pt postTexts) place(a *App, ctx context.Context, c forge.API, repo forge.Repo, texts map[string]string) error {
	total := 0
	for _, k := range pt.keys {
		total += len(pt.files[k])
	}
	if total == 0 {
		return nil
	}
	line := newUploadLine(pt.site, total, a.now())
	for _, k := range pt.keys {
		body, missing, err := a.uploadAttachments(ctx, c, repo, pt.dir, texts[k], pt.files[k], func(_ int, name string) {
			w := line.took(name, a.now())
			again := w.Done > 1
			a.post(func() { a.rowWait(pt.card, pt.item, w, again) })
		})
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			return fmt.Errorf("%s did not take %s: nothing was posted", pt.site, missing[0])
		}
		texts[k] = body
	}
	a.post(func() { a.rowWaitAgain(pt.card, pt.item) })
	return nil
}

type uploadLine struct {
	site  string
	total int64
	w     core.StepWait
	rate  core.CountRate
}

func newUploadLine(site string, total int, since time.Time) *uploadLine {
	return &uploadLine{site: site, total: int64(total), w: core.StepWait{Since: since, Who: site}}
}

func (l *uploadLine) took(name string, now time.Time) core.StepWait {
	l.w.What = l.site + " is taking " + name
	l.rate.Count(&l.w, l.w.Done+1, l.total, core.WaitItems, now)
	return l.w
}
