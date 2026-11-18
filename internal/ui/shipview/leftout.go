package shipview

import (
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const notCommittedTag = "not in the last commit"

func leftOutTag(why review.LeftOutReason, size int64) string {
	if why == review.LeftLarge {
		return uiview.ByteCount(size)
	}
	return string(why)
}
