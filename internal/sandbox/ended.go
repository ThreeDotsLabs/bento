package sandbox

import "context"

func EndWithItsTerminal(ctx context.Context, eng Engine, id, pane string) error {
	err := eng.Remove(ctx, id)
	if pane == "" {
		return err
	}
	list, lerr := eng.List(ctx, map[string]string{LabelPane: pane, LabelKind: KindFirewall})
	if lerr != nil {
		return lerr
	}
	for _, c := range list {
		_ = eng.Remove(ctx, c.ID)
	}
	return err
}
