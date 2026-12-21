package app

func symbolsLoading(s *langSession) bool {
	return s.state == "starting" || s.state == "loading"
}

func (a *App) langWhoLocked(s *langSession) string {
	name := s.adapter.Name()
	if s.remEnv == "" {
		return name
	}
	if h, ok := a.State.RemEnv(s.remEnv); ok {
		return name + " on " + h.Name
	}
	return name
}
