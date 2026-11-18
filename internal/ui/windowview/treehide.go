package windowview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func hiddenID(shown, total int, filtering bool) string {
	if filtering {
		return fmt.Sprintf("%d of %d", shown, total)
	}
	return uiview.Itoa(total)
}
