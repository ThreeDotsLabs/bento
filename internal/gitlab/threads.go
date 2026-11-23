package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type discussionREST struct {
	ID             string     `json:"id"`
	IndividualNote bool       `json:"individual_note"`
	Notes          []noteREST `json:"notes"`
}

type noteREST struct {
	ID         int64         `json:"id"`
	Body       string        `json:"body"`
	Author     restUser      `json:"author"`
	CreatedAt  time.Time     `json:"created_at"`
	System     bool          `json:"system"`
	Resolvable bool          `json:"resolvable"`
	Resolved   bool          `json:"resolved"`
	Position   *positionREST `json:"position"`
}

type positionREST struct {
	BaseSHA      string     `json:"base_sha,omitempty"`
	StartSHA     string     `json:"start_sha,omitempty"`
	HeadSHA      string     `json:"head_sha,omitempty"`
	OldPath      string     `json:"old_path,omitempty"`
	NewPath      string     `json:"new_path,omitempty"`
	PositionType string     `json:"position_type,omitempty"`
	OldLine      *int       `json:"old_line,omitempty"`
	NewLine      *int       `json:"new_line,omitempty"`
	LineRange    *lineRange `json:"line_range,omitempty"`
}

type lineRange struct {
	Start rangeEnd `json:"start"`
	End   rangeEnd `json:"end"`
}

type rangeEnd struct {
	LineCode string `json:"line_code"`
	Type     string `json:"type"`
	OldLine  *int   `json:"old_line,omitempty"`
	NewLine  *int   `json:"new_line,omitempty"`
}

func (p *positionREST) onLines() bool {
	return p != nil && (p.NewPath != "" || p.OldPath != "")
}

func placeOf(p *positionREST) (path, side string, line, start int) {
	path = p.NewPath
	if path == "" {
		path = p.OldPath
	}
	side = forge.SideRight
	switch {
	case p.NewLine != nil:
		line = *p.NewLine
	case p.OldLine != nil:
		side, line = forge.SideLeft, *p.OldLine
		if p.OldPath != "" {
			path = p.OldPath
		}
	}
	if lr := p.LineRange; lr != nil {
		from := lr.Start.NewLine
		if side == forge.SideLeft {
			from = lr.Start.OldLine
		}
		if from != nil && *from < line {
			start = *from
		}
	}
	return path, side, line, start
}

func (c *Client) readThreads(ctx context.Context, project string, iid int, mrURL, head string, d *forge.Detail) error {
	for page := 1; page <= restPages; page++ {
		var got []discussionREST
		if _, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/discussions?per_page=100&page=%d", mrPath(project, iid), page), nil, &got); err != nil {
			return err
		}
		for _, ds := range got {
			if len(ds.Notes) == 0 || ds.Notes[0].System {
				continue
			}
			first := ds.Notes[0]
			if !first.Position.onLines() {
				for _, n := range ds.Notes {
					d.Events = append(d.Events, forge.Event{Kind: forge.EventComment, ID: noteID(n.ID), Actor: n.Author.Username, At: n.CreatedAt, Body: n.Body})
				}
				continue
			}
			t := forge.Thread{ID: threadID(d.PR.ID, ds.ID), Resolved: first.Resolved, URL: noteURL(mrURL, first.ID),
				Outdated: head != "" && first.Position.HeadSHA != "" && first.Position.HeadSHA != head}
			t.Path, t.Side, t.Line, t.StartLine = placeOf(first.Position)
			for _, n := range ds.Notes {
				if n.System {
					continue
				}
				t.Comments = append(t.Comments, forge.ThreadComment{ID: noteID(n.ID), Author: n.Author.Username, Body: n.Body, Created: n.CreatedAt, URL: noteURL(mrURL, n.ID)})
				if n.Resolvable && !n.Resolved {
					t.Resolved = false
				}
			}
			d.Threads = append(d.Threads, t)
		}
		if len(got) < 100 {
			break
		}
	}
	return nil
}

func noteURL(mrURL string, id int64) string {
	if mrURL == "" {
		return ""
	}
	return fmt.Sprintf("%s#note_%d", mrURL, id)
}

type draftNote struct {
	ID           int64         `json:"id"`
	DiscussionID *string       `json:"discussion_id"`
	Note         string        `json:"note"`
	Position     *positionREST `json:"position"`
}

func (c *Client) draftNotes(ctx context.Context, project string, iid int) ([]draftNote, error) {
	var out []draftNote
	for page := 1; page <= restPages; page++ {
		var got []draftNote
		if _, err := c.rest(ctx, http.MethodGet, fmt.Sprintf("%s/draft_notes?per_page=100&page=%d", mrPath(project, iid), page), nil, &got); err != nil {
			return nil, err
		}
		out = append(out, got...)
		if len(got) < 100 {
			break
		}
	}
	return out, nil
}

func (c *Client) readPending(ctx context.Context, project string, iid int, d *forge.Detail) error {
	drafts, err := c.draftNotes(ctx, project, iid)
	if err != nil {
		return err
	}
	if len(drafts) > 0 {
		d.PendingReview = d.PR.ID
	}
	for _, dn := range drafts {
		cm := forge.ThreadComment{ID: draftID(dn.ID), Author: d.Viewer, Body: dn.Note, Pending: true}
		switch {
		case dn.DiscussionID != nil && *dn.DiscussionID != "":
			id := threadID(d.PR.ID, *dn.DiscussionID)
			for i := range d.Threads {
				if d.Threads[i].ID == id {
					d.Threads[i].Comments = append(d.Threads[i].Comments, cm)
				}
			}
		case dn.Position.onLines():
			t := forge.Thread{ID: threadID(d.PR.ID, draftID(dn.ID)), Comments: []forge.ThreadComment{cm}}
			t.Path, t.Side, t.Line, t.StartLine = placeOf(dn.Position)
			d.Threads = append(d.Threads, t)
		}
	}
	return nil
}
