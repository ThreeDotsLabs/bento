package forge

type ChecksSummary struct {
	Known       bool
	Unread      string
	Required    int
	Other       int
	Cancelled   int
	Pending     int
	Unprotected bool
}

func (s ChecksSummary) Blocking() bool {
	if s.Unprotected {
		return s.Other > 0
	}
	return s.Required > 0
}

func (s ChecksSummary) Weak() bool {
	return !s.Blocking() && s.Required+s.Other+s.Cancelled > 0
}

func (s ChecksSummary) Failed() int { return s.Required + s.Other + s.Cancelled }

func CheckOutcome(c Check) string {
	if c.Status != "" && c.Status != "COMPLETED" {
		return "PENDING"
	}
	switch c.Conclusion {
	case "SUCCESS":
		return "SUCCESS"
	case "FAILURE", "ERROR", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE":
		return "FAILURE"
	case "CANCELLED":
		return "CANCELLED"
	case "PENDING", "EXPECTED":
		return "PENDING"
	}
	return ""
}

func SummariseChecks(cs []Check) ChecksSummary {
	s := ChecksSummary{Known: true, Unprotected: true}
	for _, c := range cs {
		if c.Required {
			s.Unprotected = false
			break
		}
	}
	for _, c := range cs {
		switch CheckOutcome(c) {
		case "FAILURE":
			if c.Required {
				s.Required++
			} else {
				s.Other++
			}
		case "CANCELLED":
			if c.Required {
				s.Required++
			} else {
				s.Cancelled++
			}
		case "PENDING":
			s.Pending++
		}
	}
	return s
}

func Latest(cs []Check) []Check {
	type key struct{ name, workflow, event, app string }
	newest := map[key]int64{}
	for _, c := range cs {
		k := key{c.Name, c.Workflow, c.Event, c.App}
		newest[k] = max(newest[k], c.Seq)
	}
	out := make([]Check, 0, len(cs))
	for _, c := range cs {
		if c.Seq < newest[key{c.Name, c.Workflow, c.Event, c.App}] {
			continue
		}
		out = append(out, c)
	}
	return out
}

func GradeChecks(pr *PR, cs []Check) {
	cs = Latest(cs)
	pr.ChecksSummary = SummariseChecks(cs)
	pr.Failed, pr.FailedWeak = FailedChecks(cs)
}

func FailedChecks(cs []Check) (blocking, weak []string) {
	protected := false
	for _, c := range cs {
		protected = protected || c.Required
	}
	for _, c := range cs {
		if CheckOutcome(c) != "FAILURE" {
			continue
		}
		if c.Required || !protected {
			blocking = append(blocking, c.Name)
		} else {
			weak = append(weak, c.Name)
		}
	}
	return blocking, weak
}
