package core

type ImportantFile struct {
	Path  string `json:"path"`
	Level string `json:"level"`
	Why   string `json:"why"`
}

func importanceRank(level string) int {
	switch level {
	case "critical":
		return 3
	case "core":
		return 2
	case "notable":
		return 1
	}
	return 0
}

func (c ApprovalCard) ShipImportant() map[string]ImportantFile {
	var out map[string]ImportantFile
	for _, it := range c.Items {
		if (it.Kind != KindCommit && it.Kind != KindPush) || it.Step == nil {
			continue
		}
		for _, f := range it.Step.Important {
			if have, ok := out[f.Path]; ok && importanceRank(have.Level) >= importanceRank(f.Level) {
				continue
			}
			if out == nil {
				out = map[string]ImportantFile{}
			}
			out[f.Path] = f
		}
	}
	return out
}
