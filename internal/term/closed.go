package term

import "gioui.org/io/key"

type closedEmulator struct{ last Snapshot }

func (closedEmulator) Write(p []byte) (int, error)        { return 0, errClosed }
func (closedEmulator) Resize(int, int)                    {}
func (c closedEmulator) Snapshot() Snapshot               { return c.last }
func (closedEmulator) Scroll(int)                         {}
func (closedEmulator) ScrollToBottom()                    {}
func (closedEmulator) SetColours(Colours)                 {}
func (closedEmulator) Responses() []byte                  { return nil }
func (closedEmulator) SetMetrics(int, int, int)           {}
func (closedEmulator) Mouse(MouseEvent)                   {}
func (closedEmulator) EncodeMouse(MouseReport) []byte     { return nil }
func (closedEmulator) LinkAt(int, int) string             { return "" }
func (closedEmulator) ClearScreen() bool                  { return false }
func (closedEmulator) Reset()                             {}
func (closedEmulator) SelectAll()                         {}
func (closedEmulator) ClearSelection()                    {}
func (closedEmulator) SelectionText() (string, bool)      { return "", false }
func (closedEmulator) Paste(string) error                 { return errClosed }
func (closedEmulator) EncodeKey(key.Event, string) []byte { return nil }
func (closedEmulator) Modes() Modes                       { return Modes{} }
func (closedEmulator) Text(bool) string                   { return "" }
func (closedEmulator) History() string                    { return "" }
func (closedEmulator) ScrollToRow(int)                    {}
func (closedEmulator) SelectRange(int, int, int, int)     {}
func (closedEmulator) Scrollback() (lines, cols int)      { return 0, 0 }
func (closedEmulator) Busy() bool                         { return false }
func (c closedEmulator) Title() string                    { return c.last.Title }
func (closedEmulator) TakeCopied() (string, bool)         { return "", false }
func (closedEmulator) Close() error                       { return nil }

var _ Emulator = closedEmulator{}
