package menus

import (
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func PictureRows(ask core.PictureAsk, choose func(int)) []MenuItem {
	rows := []MenuItem{{Id: "paste-why", Label: ask.Why, Disabled: true}}
	for i, c := range ask.Choices {
		rows = append(rows, MenuItem{Id: "paste-pictures-" + strconv.Itoa(i+1), Label: c, Number: strconv.Itoa(i + 1), Action: func() { choose(i) }})
	}
	return append(rows, Separator(), MenuItem{Id: "paste-nothing", Label: "Paste Nothing", Hint: "Esc", Action: func() {}})
}
