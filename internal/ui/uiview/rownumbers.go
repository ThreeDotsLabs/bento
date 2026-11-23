package uiview

import "gioui.org/io/key"

func FieldDigit(e key.Event, query string) int {
	if e.State != key.Press || len(e.Name) != 1 || e.Name < "1" || e.Name > "9" {
		return 0
	}
	switch e.Modifiers {
	case RecentNumberMods():
	case 0:
		if query != "" {
			return 0
		}
	default:
		return 0
	}
	return int(e.Name[0] - '0')
}
