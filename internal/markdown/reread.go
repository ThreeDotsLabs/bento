package markdown

import (
	"slices"
)

func (d *Doc) Reread(i, j, from, by int, src string) int {
	named, first, end := "", len(d.Blocks), len(d.Blocks)
	if i < len(d.Parts) {
		named, first = d.Parts[i].file, d.Parts[i].First
	}
	if j < len(d.Parts) {
		end = d.Parts[j].First
	}
	sub := parseDoc([]byte(src), from == 1, d.refs, named)
	shift(sub.Blocks, from-1)
	for k := range sub.Parts {
		p := &sub.Parts[k]
		p.From, p.To = p.From+from-1, p.To+from-1
		p.First, p.End = p.First+first, p.End+first
	}
	shift(d.Blocks[end:], by)
	more := len(sub.Blocks) - (end - first)
	for k := j; k < len(d.Parts); k++ {
		p := &d.Parts[k]
		p.From, p.To, p.First, p.End = p.From+by, p.To+by, p.First+more, p.End+more
	}
	d.Blocks = slices.Replace(d.Blocks, first, end, sub.Blocks...)
	d.Parts = slices.Replace(d.Parts, i, j, sub.Parts...)
	return len(sub.Parts)
}

func (d *Doc) Stretch(p, by int) {
	part := &d.Parts[p]
	b := &d.Blocks[part.First]
	b.To += by
	if b.HTMLFrom > 0 {
		b.HTMLTo += int32(by)
	}
	shift(d.Blocks[part.End:], by)
	part.To += by
	for k := p + 1; k < len(d.Parts); k++ {
		d.Parts[k].From += by
		d.Parts[k].To += by
	}
}

func (d *Doc) RereadItems(p, i, j, by int, src string) (n int, ok bool) {
	part := &d.Parts[p]
	if part.End != part.First+1 || d.Blocks[part.First].Kind != List {
		return 0, false
	}
	l := &d.Blocks[part.First]
	from := l.Items[i].From
	sub := parseDoc([]byte(src), false, d.refs, part.file)
	if len(sub.Parts) != 1 || len(sub.Blocks) != 1 || sub.Blocks[0].Kind != List || sub.Blocks[0].Ordered != l.Ordered {
		return 0, false
	}
	shift(sub.Blocks, from-1)
	items := sub.Blocks[0].Items
	if by != 0 {
		rest := []Block{{Kind: List, Items: l.Items[j:]}}
		shift(rest, by)
		shift(d.Blocks[part.End:], by)
		l.To += by
		part.To += by
		for k := p + 1; k < len(d.Parts); k++ {
			d.Parts[k].From += by
			d.Parts[k].To += by
		}
	}
	if len(items) == j-i {
		copy(l.Items[i:j], items)
	} else {
		l.Items = slices.Concat(l.Items[:i], items, l.Items[j:])
	}
	part.Refs = part.Refs || refersOut(sub.Blocks)
	return len(items), true
}
