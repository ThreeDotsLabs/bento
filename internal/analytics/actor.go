package analytics

import "context"

type Actor int

const (
	You Actor = iota + 1
	Concierge
	Agents
	Bento
)

const actors = 4

func (a Actor) String() string {
	switch a {
	case You:
		return "you"
	case Concierge:
		return "concierge"
	case Agents:
		return "agents"
	case Bento:
		return "bento"
	}
	return "nobody"
}

type actorKey struct{}

func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

func ActorOf(ctx context.Context) Actor {
	a, _ := ctx.Value(actorKey{}).(Actor)
	return a
}
