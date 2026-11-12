package core

import "strings"

const KindRequestReview ApprovalKind = "request_review"

const ParamReviewers = "reviewers"

func ReviewersOf(it ApprovalItem) []string { return SplitLogins(it.Param(ParamReviewers)) }

func SplitLogins(s string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		f = strings.TrimPrefix(f, "@")
		if f != "" && !containsFold(out, f) {
			out = append(out, f)
		}
	}
	return out
}

func containsFold(xs []string, s string) bool {
	for _, x := range xs {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

func RequestReviewTitle(logins []string) string {
	return "Re-request review from " + AndList(logins)
}

func AndList(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}
