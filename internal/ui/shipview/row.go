package shipview

import "github.com/ThreeDotsLabs/bento/internal/core"

type SentenceKey struct {
	Row                         core.ID
	Doing, Step, Title          string
	Percent, Done, Total, N, Of int
}

type SentenceCache struct {
	Key          SentenceKey
	Name, Detail string
}
