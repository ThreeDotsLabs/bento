package term

import "github.com/ThreeDotsLabs/bento/internal/procargs"

func (s *Session) Cwd() (dir string, ok bool) {
	p := s.process()
	if p == nil {
		return "", false
	}
	select {
	case <-s.waited:
		return "", false
	default:
	}
	dir, err := procargs.Dir(p.Pid)
	if err != nil || dir == "" {
		return "", false
	}
	return dir, true
}
