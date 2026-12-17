package search

import "gioui.org/widget"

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
}

type RankKey struct {
	Query string
	Tab   SearchFilter
	Rows  int
}
