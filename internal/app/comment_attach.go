package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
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
		paths, err := checkAttachments(a.Files, dir, named)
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
	dir   string
	keys  []string
	files map[string][]string
}

func (a *App) postTextsOf(it core.ApprovalItem) (postTexts, error) {
	pt := postTexts{files: map[string][]string{}}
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

func (pt postTexts) place(a *App, ctx context.Context, c github.API, repo github.Repo, texts map[string]string) error {
	for _, k := range pt.keys {
		body, missing, err := uploadAttachments(a.Files, ctx, c, repo, pt.dir, texts[k], pt.files[k], nil)
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			return fmt.Errorf("GitHub did not take %s: nothing was posted", missing[0])
		}
		texts[k] = body
	}
	return nil
}
