package hookevent

import "slices"

func Told(event string) bool {
	return Sent(event) && event != PermissionRequest && event != Clipboard && event != Typed && event != Rewake && event != Password
}

type Limits struct {
	Hooks, Bytes                 int
	HooksPerAgent, BytesPerAgent int
}

var KeptLimits = Limits{Hooks: 16384, Bytes: 128 << 20, HooksPerAgent: 4096, BytesPerAgent: 64 << 20}

type KeptHook struct {
	Agent string
	Raw   []byte
	ends  bool
}

type Kept struct {
	Limits  Limits
	hooks   []KeptHook
	bytes   int
	dropped int
}

func (k *Kept) Keep(agent string, raw []byte) bool { return k.KeepHook(agent, "", raw) }

func (k *Kept) KeepHook(agent, event string, raw []byte) bool {
	l := k.limits()
	ends := Status(event) == Idle
	if !k.over(agent, len(raw), l) {
		k.add(agent, raw, ends)
		return true
	}
	if !ends || len(raw) > l.BytesPerAgent || len(raw) > l.Bytes {
		k.dropped++
		return false
	}
	for k.over(agent, len(raw), l) {
		i := k.oldestToDrop(agent, len(raw), l)
		if i < 0 {
			k.dropped++
			return false
		}
		k.bytes -= len(k.hooks[i].Raw)
		k.hooks = slices.Delete(k.hooks, i, i+1)
		k.dropped++
	}
	k.add(agent, raw, true)
	return true
}

func (k *Kept) limits() Limits {
	if k.Limits == (Limits{}) {
		return KeptLimits
	}
	return k.Limits
}

func (k *Kept) add(agent string, raw []byte, ends bool) {
	k.hooks = append(k.hooks, KeptHook{Agent: agent, Raw: raw, ends: ends})
	k.bytes += len(raw)
}

func (k *Kept) over(agent string, size int, l Limits) bool {
	n, mine := k.mine(agent)
	return n >= l.HooksPerAgent || mine+size > l.BytesPerAgent || len(k.hooks) >= l.Hooks || k.bytes+size > l.Bytes
}

func (k *Kept) mine(agent string) (n, size int) {
	for _, h := range k.hooks {
		if h.Agent == agent {
			n++
			size += len(h.Raw)
		}
	}
	return n, size
}

func (k *Kept) oldestToDrop(agent string, size int, l Limits) int {
	n, mine := k.mine(agent)
	ownFull := n >= l.HooksPerAgent || mine+size > l.BytesPerAgent
	for i, h := range k.hooks {
		if !h.ends && h.Agent == agent {
			return i
		}
	}
	if ownFull {
		return -1
	}
	for i, h := range k.hooks {
		if !h.ends {
			return i
		}
	}
	return -1
}

func (k *Kept) Take() ([]KeptHook, int) {
	hooks, dropped := k.hooks, k.dropped
	k.hooks, k.bytes, k.dropped = nil, 0, 0
	return hooks, dropped
}

func (k *Kept) GiveBack(hooks []KeptHook) {
	for _, h := range hooks {
		k.bytes += len(h.Raw)
	}
	k.hooks = append(slices.Clone(hooks), k.hooks...)
}

func (k *Kept) Of(agent string) []KeptHook {
	var out []KeptHook
	for _, h := range k.hooks {
		if h.Agent == agent {
			out = append(out, h)
		}
	}
	return out
}

func (k *Kept) TakeOf(agent string) []KeptHook {
	var out []KeptHook
	k.hooks = slices.DeleteFunc(k.hooks, func(h KeptHook) bool {
		if h.Agent != agent {
			return false
		}
		out = append(out, h)
		k.bytes -= len(h.Raw)
		return true
	})
	return out
}

func (k *Kept) Hooks() []KeptHook { return k.hooks }

func (k *Kept) Dropped() int { return k.dropped }

func (k *Kept) Drop(n int) { k.dropped += n }
