package kit

import "time"

func (u *Kit) WakeAt(t time.Time) {
	if u.Wake.IsZero() || t.Before(u.Wake) {
		u.Wake = t
	}
}
