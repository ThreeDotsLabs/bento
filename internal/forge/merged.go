package forge

import "time"

type MergedPR struct {
	Number   int
	Title    string
	HeadOID  string
	BaseRef  string
	MergedAt time.Time
	MergedBy string
	URL      string
	Commits  []string
}

const MergedFor = 30 * 24 * time.Hour
