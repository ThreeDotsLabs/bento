package libghostty

// bento: a row's cells read in one cgo call. A renderer that reads a
// screen cell by cell pays a cgo transition for each getter of each
// cell (next, graphemes, style): 36 000 of them for a 200×60 screen a
// program rewrote, most of a 2 ms snapshot. RowReader reads what
// AppendGraphemes, StyleInto, Selected and Raw().Wide() read, with the
// same libghostty getters, for every cell of the row at once.

/*
#include <ghostty/vt.h>
#include <string.h>

// bento_row_cell is one cell as bento_row_read leaves it.
typedef struct {
	uint32_t text_off;
	uint32_t text_len;
	bool text_ok;
	bool spacer_tail;
	bool selected;
	bool style_ok;
	bool has_styling;
	bool has_foreground;
	GhosttyColorRgb foreground;
	bool has_background;
	GhosttyColorRgb background;
	bool bold;
	bool faint;
	bool italic;
	bool underline;
	bool strikethrough;
	bool inverse;
} bento_row_cell;

// bento_cell_style reads the style as render_cell_style_snapshot_get
// does (render_state_cell.go).
static GhosttyResult bento_cell_style(GhosttyRenderStateRowCells cells, bento_row_cell* out) {
	GhosttyResult result = ghostty_render_state_row_cells_get(
		cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_HAS_STYLING, &out->has_styling);
	if (result != GHOSTTY_SUCCESS) {
		return result;
	}
	if (out->has_styling) {
		GhosttyStyle style = GHOSTTY_INIT_SIZED(GhosttyStyle);
		result = ghostty_render_state_row_cells_get(
			cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_STYLE, &style);
		if (result != GHOSTTY_SUCCESS) {
			return result;
		}
		out->bold = style.bold;
		out->faint = style.faint;
		out->italic = style.italic;
		out->underline = style.underline != GHOSTTY_SGR_UNDERLINE_NONE;
		out->strikethrough = style.strikethrough;
		out->inverse = style.inverse;
	}
	result = ghostty_render_state_row_cells_get(
		cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_FG_COLOR, &out->foreground);
	if (result == GHOSTTY_SUCCESS) {
		out->has_foreground = true;
	} else if (result != GHOSTTY_INVALID_VALUE) {
		return result;
	}
	result = ghostty_render_state_row_cells_get(
		cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_BG_COLOR, &out->background);
	if (result == GHOSTTY_SUCCESS) {
		out->has_background = true;
	} else if (result != GHOSTTY_INVALID_VALUE) {
		return result;
	}
	return GHOSTTY_SUCCESS;
}

// bento_row_state is what bento_row_read carries from one call to the
// next for a row.
typedef struct {
	size_t text_len;
	bool after_wide;
	bool more;
	size_t need;
} bento_row_state;

// bento_row_read reads cells of the row from where the iterator is:
// with resume the cell it stands on first, else from the next one. It
// stops after max cells, at the row's end, or before a cell whose text
// does not fit the room left in text: then *more is true, the iterator
// stays on that cell and need is the room it takes. The wide flag is
// read only for a cell without text after one with text that is not a
// single ASCII byte (after_wide carries that across calls), and the
// selection only when selection is true.
static size_t bento_row_read(
	GhosttyRenderStateRowCells cells, bento_row_cell* out, size_t max,
	uint8_t* text, size_t text_cap, bool selection, bool resume,
	bento_row_state* st
) {
	size_t n = 0;
	size_t* text_len = &st->text_len;
	bool* after_wide = &st->after_wide;
	st->more = false;
	while (n < max) {
		if (!resume && !ghostty_render_state_row_cells_next(cells)) {
			break;
		}
		resume = false;
		bento_row_cell* c = &out[n];
		memset(c, 0, sizeof(*c));
		GhosttyBuffer buf = {
			.ptr = text_cap > *text_len ? text + *text_len : NULL,
			.cap = text_cap - *text_len,
			.len = 0,
		};
		GhosttyResult r = ghostty_render_state_row_cells_get(
			cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_GRAPHEMES_UTF8, &buf);
		if (r == GHOSTTY_OUT_OF_SPACE && buf.len > buf.cap) {
			st->more = true;
			st->need = buf.len;
			return n;
		}
		bool was_wide = *after_wide;
		*after_wide = false;
		if (r != GHOSTTY_SUCCESS || buf.len == 0) {
			if (was_wide) {
				GhosttyCell raw;
				if (ghostty_render_state_row_cells_get(cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_RAW, &raw) == GHOSTTY_SUCCESS) {
					GhosttyCellWide wide;
					if (ghostty_cell_get(raw, GHOSTTY_CELL_DATA_WIDE, &wide) == GHOSTTY_SUCCESS && wide == GHOSTTY_CELL_WIDE_SPACER_TAIL) {
						c->spacer_tail = true;
					}
				}
			}
		} else {
			c->text_ok = true;
			c->text_off = (uint32_t)*text_len;
			c->text_len = (uint32_t)buf.len;
			*text_len += buf.len;
			if (!(buf.len == 1 && text[c->text_off] < 0x80)) {
				*after_wide = true;
			}
		}
		if (selection) {
			bool sel = false;
			if (ghostty_render_state_row_cells_get(cells, GHOSTTY_RENDER_STATE_ROW_CELLS_DATA_SELECTED, &sel) == GHOSTTY_SUCCESS) {
				c->selected = sel;
			}
		}
		c->style_ok = bento_cell_style(cells, c) == GHOSTTY_SUCCESS;
		n++;
	}
	return n;
}
*/
import "C"

import "unsafe"

// RowCell is one cell RowReader read.
type RowCell struct {
	// Text is the cell's grapheme cluster as UTF-8, nil for a cell with
	// none (AppendGraphemes' answer, or its error). It is in the
	// reader's buffer, good until the next Read.
	Text []byte
	// SpacerTail is set for a cell without text after one whose text is
	// not a single ASCII byte, when it is the tail of a wide character.
	SpacerTail bool
	// Selected is Selected's answer when Read was asked for it.
	Selected bool
	// StyleOK says Style is StyleInto's answer; it failed otherwise.
	StyleOK bool
	Style   RenderCellStyle
}

// RowReader reads the cells of a row in one cgo call (bento). Reuse
// one: its buffers stay.
type RowReader struct {
	cells []C.bento_row_cell
	text  []byte
	state C.bento_row_state
	// Cells are the cells the last Read read.
	Cells []RowCell
}

// Read reads up to limit cells of rc's row from its start, as Next and
// the getters do one cell at a time. With selection it reads whether
// each cell is selected.
func (r *RowReader) Read(rc *RenderStateRowCells, limit int, selection bool) {
	if limit <= 0 {
		r.Cells = r.Cells[:0]
		return
	}
	if cap(r.cells) < limit {
		r.cells = make([]C.bento_row_cell, limit)
	}
	if cap(r.text) < 4*limit {
		r.text = make([]byte, 4*limit)
	}
	cells := r.cells[:limit]
	r.text = r.text[:cap(r.text)]
	r.state = C.bento_row_state{}
	n, resume := 0, false
	for {
		got := C.bento_row_read(rc.ptr, &cells[min(n, limit-1)], C.size_t(limit-n),
			(*C.uint8_t)(unsafe.Pointer(&r.text[0])), C.size_t(len(r.text)),
			C.bool(selection), C.bool(resume), &r.state)
		n += int(got)
		if !bool(r.state.more) {
			break
		}
		grown := make([]byte, max(2*len(r.text), int(r.state.text_len)+int(r.state.need)))
		copy(grown, r.text[:r.state.text_len])
		r.text = grown
		resume = true
	}
	if cap(r.Cells) < n {
		r.Cells = make([]RowCell, limit)
	}
	r.Cells = r.Cells[:n]
	for i := range r.Cells {
		c := &cells[i]
		out := RowCell{
			SpacerTail: bool(c.spacer_tail),
			Selected:   bool(c.selected),
			StyleOK:    bool(c.style_ok),
		}
		if bool(c.text_ok) {
			out.Text = r.text[c.text_off : c.text_off+c.text_len : c.text_off+c.text_len]
		}
		if out.StyleOK {
			out.Style = RenderCellStyle{
				Foreground:    ColorRGB{R: uint8(c.foreground.r), G: uint8(c.foreground.g), B: uint8(c.foreground.b)},
				Background:    ColorRGB{R: uint8(c.background.r), G: uint8(c.background.g), B: uint8(c.background.b)},
				HasForeground: bool(c.has_foreground),
				HasBackground: bool(c.has_background),
				HasStyling:    bool(c.has_styling),
				Bold:          bool(c.bold),
				Faint:         bool(c.faint),
				Italic:        bool(c.italic),
				Underline:     bool(c.underline),
				Strikethrough: bool(c.strikethrough),
				Inverse:       bool(c.inverse),
			}
		}
		r.Cells[i] = out
	}
}
