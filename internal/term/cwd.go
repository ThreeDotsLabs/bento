package term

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
	dir, err := processDir(p.Pid)
	if err != nil || dir == "" {
		return "", false
	}
	return dir, true
}
