package search

import (
	"hash/fnv"
	"io"

	"gioui.org/widget"
)

type SearchFilter int

const (
	FilterAll SearchFilter = iota
	FilterSpaces
	FilterAgents
	FilterTabs
	FilterFiles
	FilterActions
)

type SearchPopup struct {
	TabClicks [6]widget.Clickable
	MenuActs  []SearchItem
	NamedActs []SearchItem
	NamedFor  string
	Ranked    []SearchItem
	RankedFor RankKey
	Setting   SettingWidgets
	Tab       SearchFilter
	Results   []SearchItem
	Counted   string
	Caret     QueryCaret
	Asks      HostAsks
	Unread    string
}

type RankKey struct {
	Query  string
	Tab    SearchFilter
	Rows   int
	Greyed uint64
}

func GreyedSum(items []SearchItem) uint64 {
	h := fnv.New64a()
	for _, it := range items {
		if it.Off {
			_, _ = io.WriteString(h, it.Id)
			_, _ = io.WriteString(h, it.Why)
		}
	}
	return h.Sum64()
}
