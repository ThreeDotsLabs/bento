package buffer

type LineChange struct{ Old0, Old1, New0, New1 int }

func (c LineChange) Added() bool { return c.Old0 == c.Old1 }

func (c LineChange) Deleted() bool { return c.New0 == c.New1 }

func (c LineChange) Modified() bool { return !c.Added() && !c.Deleted() }

func LineChanges(base, cur []string, maxD int) ([]LineChange, bool) {
	hs, ok := diffLines(base, cur, maxD)
	if !ok {
		return nil, false
	}
	out := make([]LineChange, len(hs))
	for i, h := range hs {
		out[i] = LineChange{Old0: h.a0, Old1: h.a1, New0: h.b0, New1: h.b1}
	}
	return out, true
}
