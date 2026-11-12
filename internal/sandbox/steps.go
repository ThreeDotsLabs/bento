package sandbox

import "context"

type StepFunc func(name string) (end func(err error))

type stepsKey struct{}

func WithSteps(ctx context.Context, f StepFunc) context.Context {
	return context.WithValue(ctx, stepsKey{}, f)
}

func Step(ctx context.Context, name string) (end func(err error)) {
	if f, ok := ctx.Value(stepsKey{}).(StepFunc); ok && f != nil {
		return f(name)
	}
	return func(error) {}
}
