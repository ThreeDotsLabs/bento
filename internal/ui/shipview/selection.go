package shipview

func (s *changeRowState) LastSeen() int { return s.seen }

func (s *prRowState) LastSeen() int { return s.seen }
