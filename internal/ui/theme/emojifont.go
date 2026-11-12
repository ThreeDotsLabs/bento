package theme

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	giofont "gioui.org/font"
	xfont "github.com/go-text/typesetting/font"
	xopentype "github.com/go-text/typesetting/font/opentype"
)

func openEmojiFont(path string, px int) (giofont.Face, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening emoji font: %w", err)
	}
	res, err := emojiView(f, px)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("reading emoji font %s: %w", path, err)
	}
	ld, err := xopentype.NewLoader(res)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("parsing emoji font %s: %w", path, err)
	}
	fnt, err := xfont.NewFont(ld)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("loading emoji font %s: %w", path, err)
	}
	return emojiFace{fnt}, nil
}

type emojiFace struct{ font *xfont.Font }

func (e emojiFace) Face() *xfont.Face { return xfont.NewFace(e.font) }

type strike struct {
	ppem           int
	offset, length int64
	glyphs         int
}

func pickStrike(strikes []strike, px int) int {
	most := 0
	for _, s := range strikes {
		most = max(most, s.glyphs)
	}
	best := -1
	for i, s := range strikes {
		if s.glyphs < most {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		switch b := strikes[best]; {
		case b.ppem < px && s.ppem > b.ppem:
			best = i
		case s.ppem >= px && s.ppem < b.ppem:
			best = i
		}
	}
	return best
}

func emojiView(f *os.File, px int) (xopentype.Resource, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	fontOff, err := firstFontOffset(f)
	if err != nil {
		return nil, err
	}
	numTables, err := readUint16(f, fontOff+4)
	if err != nil {
		return nil, err
	}
	dir := make([]byte, 16*int(numTables))
	if _, err := f.ReadAt(dir, fontOff+12); err != nil {
		return nil, fmt.Errorf("table directory: %w", err)
	}
	header := make([]byte, 12+len(dir))
	if _, err := f.ReadAt(header[:12], fontOff); err != nil {
		return nil, fmt.Errorf("font header: %w", err)
	}
	copy(header[12:], dir)
	view := &emojiFile{f: f, fileSize: info.Size(), size: info.Size(), header: header}

	if sbixOff, sbixLen, ok := findTable(dir, "sbix"); ok {
		maxpOff, _, ok := findTable(dir, "maxp")
		if !ok {
			return nil, fmt.Errorf("the emoji font has no maxp table")
		}
		numGlyphs, err := readUint16(f, maxpOff+4)
		if err != nil {
			return nil, fmt.Errorf("glyph count: %w", err)
		}
		strikes, err := readStrikes(f, sbixOff, sbixLen, int(numGlyphs))
		if err != nil {
			return nil, err
		}
		if len(strikes) > 1 {
			keep := strikes[pickStrike(strikes, px)]
			view.sbixAt = sbixOff + keep.offset - sbixHeaderLen
			if view.sbixAt < sbixOff {
				return nil, fmt.Errorf("sbix strike at %d leaves no room for a header", keep.offset)
			}
			view.sbix = sbixHeader()
			entry := tableEntry(header[12:], "sbix")
			binary.BigEndian.PutUint32(entry[8:], uint32(view.sbixAt))
			binary.BigEndian.PutUint32(entry[12:], uint32(sbixHeaderLen+keep.length))
		}
	}

	cmap, err := restrictedCmap(f, dir)
	if err != nil {
		return nil, err
	}
	if cmap != nil {
		entry := tableEntry(header[12:], "cmap")
		binary.BigEndian.PutUint32(entry[8:], uint32(info.Size()))
		binary.BigEndian.PutUint32(entry[12:], uint32(len(cmap)))
		view.cmap = cmap
		view.size += int64(len(cmap))
	}
	if view.sbix == nil && view.cmap == nil {
		return f, nil
	}
	return view, nil
}

func restrictedCmap(f *os.File, dir []byte) ([]byte, error) {
	off, length, ok := findTable(dir, "cmap")
	if !ok {
		return nil, nil
	}
	src := make([]byte, length)
	if _, err := f.ReadAt(src, off); err != nil {
		return nil, fmt.Errorf("character map: %w", err)
	}
	groups, err := readCmapGroups(src)
	if groups == nil {
		return nil, err
	}
	return pictureCmap(groups)
}

const sbixHeaderLen = 12

func sbixHeader() []byte {
	b := make([]byte, sbixHeaderLen)
	binary.BigEndian.PutUint16(b, 1)
	binary.BigEndian.PutUint16(b[2:], 1)
	binary.BigEndian.PutUint32(b[4:], 1)
	binary.BigEndian.PutUint32(b[8:], sbixHeaderLen)
	return b
}

func firstFontOffset(f *os.File) (int64, error) {
	var magic [4]byte
	if _, err := f.ReadAt(magic[:], 0); err != nil {
		return 0, fmt.Errorf("font magic: %w", err)
	}
	if string(magic[:]) != "ttcf" {
		return 0, nil
	}
	off, err := readUint32(f, 12)
	return int64(off), err
}

func findTable(dir []byte, tag string) (offset, length int64, ok bool) {
	e := tableEntry(dir, tag)
	if e == nil {
		return 0, 0, false
	}
	return int64(binary.BigEndian.Uint32(e[8:])), int64(binary.BigEndian.Uint32(e[12:])), true
}

func tableEntry(dir []byte, tag string) []byte {
	for i := 0; i+16 <= len(dir); i += 16 {
		if string(dir[i:i+4]) == tag {
			return dir[i : i+16]
		}
	}
	return nil
}

func readStrikes(f *os.File, sbixOff, sbixLen int64, numGlyphs int) ([]strike, error) {
	n, err := readUint32(f, sbixOff+4)
	if err != nil {
		return nil, fmt.Errorf("sbix strike count: %w", err)
	}
	offsets := make([]byte, 4*int(n))
	if _, err := f.ReadAt(offsets, sbixOff+8); err != nil {
		return nil, fmt.Errorf("sbix strike offsets: %w", err)
	}
	strikes := make([]strike, n)
	for i := range strikes {
		off := int64(binary.BigEndian.Uint32(offsets[4*i:]))
		if off <= 0 || off >= sbixLen {
			return nil, fmt.Errorf("sbix strike %d lies outside the table", i)
		}
		ppem, err := readUint16(f, sbixOff+off)
		if err != nil {
			return nil, fmt.Errorf("sbix strike %d: %w", i, err)
		}
		strikes[i] = strike{ppem: int(ppem), offset: off}
	}
	for i := range strikes {
		end := sbixLen
		if i+1 < len(strikes) {
			end = strikes[i+1].offset
		}
		if end <= strikes[i].offset {
			return nil, fmt.Errorf("sbix strike %d ends before it starts", i)
		}
		strikes[i].length = end - strikes[i].offset
		offs := make([]byte, 4*(numGlyphs+1))
		if _, err := f.ReadAt(offs, sbixOff+strikes[i].offset+4); err != nil {
			return nil, fmt.Errorf("sbix strike %d glyph offsets: %w", i, err)
		}
		for g := range numGlyphs {
			if binary.BigEndian.Uint32(offs[4*g+4:]) > binary.BigEndian.Uint32(offs[4*g:]) {
				strikes[i].glyphs++
			}
		}
	}
	return strikes, nil
}

func readUint16(f *os.File, off int64) (uint16, error) {
	var b [2]byte
	if _, err := f.ReadAt(b[:], off); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(b[:]), nil
}

func readUint32(f *os.File, off int64) (uint32, error) {
	var b [4]byte
	if _, err := f.ReadAt(b[:], off); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(b[:]), nil
}

type emojiFile struct {
	f        *os.File
	fileSize int64
	size     int64
	pos      int64
	header   []byte
	sbix     []byte
	sbixAt   int64
	cmap     []byte
}

func (e *emojiFile) Read(p []byte) (int, error) {
	n, err := e.ReadAt(p, e.pos)
	e.pos += int64(n)
	return n, err
}

func (e *emojiFile) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		e.pos = off
	case io.SeekCurrent:
		e.pos += off
	case io.SeekEnd:
		e.pos = e.size + off
	default:
		return 0, fmt.Errorf("seek: unknown whence %d", whence)
	}
	if e.pos < 0 {
		return 0, fmt.Errorf("seek before the start of the file")
	}
	return e.pos, nil
}

func (e *emojiFile) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("read at %d", off)
	}
	if off >= e.size {
		return 0, io.EOF
	}
	want := len(p)
	if rest := e.size - off; int64(want) > rest {
		p = p[:rest]
	}
	if off < e.fileSize {
		fromFile := min(int64(len(p)), e.fileSize-off)
		if _, err := e.f.ReadAt(p[:fromFile], off); err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
	}
	overlay(p, off, e.header, 0)
	overlay(p, off, e.sbix, e.sbixAt)
	overlay(p, off, e.cmap, e.fileSize)
	if len(p) < want {
		return len(p), io.EOF
	}
	return len(p), nil
}

func overlay(dst []byte, off int64, src []byte, at int64) {
	lo := max(off, at)
	hi := min(off+int64(len(dst)), at+int64(len(src)))
	if lo < hi {
		copy(dst[lo-off:hi-off], src[lo-at:hi-at])
	}
}

func pictureCmap(groups [][3]uint32) ([]byte, error) {
	var kept [][3]uint32
	for _, g := range groups {
		for _, r := range append(append([][2]rune{}, EmojiRanges...), neutralRanges...) {
			first, last := max(g[0], uint32(r[0])), min(g[1], uint32(r[1]))
			if first > last {
				continue
			}
			kept = append(kept, [3]uint32{first, last, g[2] + (first - g[0])})
		}
	}
	if len(kept) == 0 {
		return nil, fmt.Errorf("no emoji left in the character map")
	}
	const headerLen, subtableHeaderLen = 12, 16
	out := make([]byte, headerLen+subtableHeaderLen+12*len(kept))
	be := binary.BigEndian
	be.PutUint16(out[0:], 0)
	be.PutUint16(out[2:], 1)
	be.PutUint16(out[4:], 0)
	be.PutUint16(out[6:], 4)
	be.PutUint32(out[8:], headerLen)
	be.PutUint16(out[headerLen:], 12)
	be.PutUint32(out[headerLen+4:], uint32(len(out)-headerLen))
	be.PutUint32(out[headerLen+12:], uint32(len(kept)))
	for i, g := range kept {
		at := out[headerLen+subtableHeaderLen+12*i:]
		be.PutUint32(at[0:], g[0])
		be.PutUint32(at[4:], g[1])
		be.PutUint32(at[8:], g[2])
	}
	return out, nil
}

func readCmapGroups(src []byte) ([][3]uint32, error) {
	be := binary.BigEndian
	if len(src) < 4 {
		return nil, fmt.Errorf("character map is %d bytes", len(src))
	}
	for i := range int(be.Uint16(src[2:])) {
		rec := 4 + 8*i
		if rec+8 > len(src) {
			break
		}
		off := int(be.Uint32(src[rec+4:]))
		if off+16 > len(src) || be.Uint16(src[off:]) != 12 {
			continue
		}
		n := int(be.Uint32(src[off+12:]))
		if off+16+12*n > len(src) {
			return nil, fmt.Errorf("character map claims %d groups, past its end", n)
		}
		groups := make([][3]uint32, n)
		for g := range groups {
			at := src[off+16+12*g:]
			groups[g] = [3]uint32{be.Uint32(at[0:]), be.Uint32(at[4:]), be.Uint32(at[8:])}
		}
		return groups, nil
	}
	return nil, nil
}
