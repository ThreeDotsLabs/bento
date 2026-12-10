package term

import "github.com/ThreeDotsLabs/bento/internal/ptymode"

func (s *Session) PasswordPrompt() (on, known bool) {
	if s.passwordPrompt != nil {
		return s.passwordPrompt()
	}
	if s.process() == nil {
		return false, false
	}
	return ptymode.PasswordPrompt(s.pty)
}
