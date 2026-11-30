package shipview

import (
	"path"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ownEdit struct {
	content  string
	reviewed bool
	asked    bool
	at       time.Time
}

const ownEditFor = 5 * time.Second

func (u *ShipView) shipEditOf(c *ShipCtx, sc *ShipChanges, f *uiview.ShipFile) {
	newer := false
	if pin, ok := c.Wt.Changes.Pin(f.File.Path); ok && pin.Newer() {
		newer = true
	}
	_, mine := sc.own[f.File.Path]
	sc.src.Editable = f.Src == SrcDraft && (!newer || mine)
	sc.src.Newer = f.Src == SrcDraft && newer && !mine
	if sc.src.Saved == nil {
		sc.src.Saved = func(p string) { sc.noteWrite(u, p) }
	}
	u.followOwnEdits(c, sc)
}

func (sc *ShipChanges) noteWrite(u *ShipView, p string) {
	if _, ok := sc.own[p]; ok {
		return
	}
	card, ok := u.State().Card(sc.Card)
	if !ok {
		return
	}
	wt, ok := u.State().Worktree(card.ShipFor())
	if !ok {
		return
	}
	f := sc.draftFile(p)
	if f == nil {
		return
	}
	rf := u.shipFileOf(wt, sc.Ship.read, f)
	if sc.own == nil {
		sc.own = map[string]*ownEdit{}
	}
	sc.own[p] = &ownEdit{content: rf.Content, reviewed: rf.Mark == core.Reviewed, at: u.Now()}
}

func (sc *ShipChanges) draftFile(p string) *uiview.ShipFile {
	o := sc.Ship.Order
	for i := range o {
		if o[i].Src == SrcDraft && o[i].File.Path == p {
			return &o[i]
		}
	}
	return nil
}

func (u *ShipView) followOwnEdits(c *ShipCtx, sc *ShipChanges) {
	for p, o := range sc.own {
		f := sc.draftFile(p)
		if f == nil {
			delete(sc.own, p)
			continue
		}
		if pin, ok := c.Wt.Changes.Pin(p); ok && pin.Newer() {
			if !o.asked {
				o.asked = true
				cmd := core.TakeNewerOnDisk{WorktreeID: c.Wt.ID, Paths: []string{p}}
				if c.hasStep {
					cmd.CardID, cmd.ItemID = c.Card.ID, c.step.ID
				}
				u.Sink().Push(cmd)
			}
			continue
		}
		rf := u.shipFileOf(c.Wt, sc.Ship.read, f)
		if rf.Content == o.content {
			if u.Now().Sub(o.at) > ownEditFor {
				delete(sc.own, p)
			} else {
				u.WakeAt(o.at.Add(ownEditFor))
			}
			continue
		}
		if o.reviewed && rf.Mark != core.Reviewed {
			u.shipSetReviewed(c.Wt, []uiview.ShipReadFile{rf}, true)
		}
		delete(sc.own, p)
	}
}

func (u *ShipView) ShipEditWaits(card core.ApprovalCard) string {
	wt := card.ShipFor()
	if wt == "" {
		return ""
	}
	if p := u.DiffEditUnsaved(wt); p != "" {
		u.SaveDiffEdit()
		return p
	}
	for _, sc := range u.ShipSteps {
		if sc == nil || sc.Card != card.ID {
			continue
		}
		for p, o := range sc.own {
			if u.Now().Sub(o.at) <= ownEditFor {
				return p
			}
		}
	}
	return ""
}

func (u *ShipView) SayEditWaits(p string) {
	u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: "What you typed in " + path.Base(p) + " is on its way into the commit", Body: "Approve again in a moment: the commit then takes what you typed.", Info: true}})
}
