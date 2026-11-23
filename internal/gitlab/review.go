package gitlab

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type reviewerNode struct {
	Username    string `json:"username"`
	Interaction *struct {
		ReviewState string     `json:"reviewState"`
		ApprovedAt  *time.Time `json:"approvedAt"`
		UpdatedAt   *time.Time `json:"updatedAt"`
	} `json:"mergeRequestInteraction"`
}

func (r reviewerNode) state() string {
	if r.Interaction == nil {
		return ""
	}
	return r.Interaction.ReviewState
}

func reviewStateOf(s string) (review, opinion string, asked bool) {
	switch s {
	case "APPROVED":
		return forge.ReviewApproved, forge.ReviewApproved, false
	case "REQUESTED_CHANGES":
		return forge.ReviewChangesRequested, forge.ReviewChangesRequested, false
	case "UNAPPROVED":
		return forge.ReviewDismissed, forge.ReviewDismissed, true
	case "REVIEWED":
		return forge.ReviewCommented, "", false
	case "UNREVIEWED", "REVIEW_STARTED", "":
		return "", "", true
	}
	return "", "", true
}

type reviews struct {
	Decision string
	Opinions []forge.Opinion
	Reviews  []forge.Review
	Asked    []string
}

func reviewsOf(pr string, approvedBy []string, reviewers []reviewerNode, required, left *int, status string) reviews {
	var out reviews
	when := map[string]time.Time{}
	verdict := map[string]string{}
	var order []string
	for _, r := range reviewers {
		review, opinion, asked := reviewStateOf(r.state())
		if asked {
			out.Asked = append(out.Asked, r.Username)
		}
		if review == "" {
			continue
		}
		order = append(order, r.Username)
		verdict[r.Username] = review
		if r.Interaction != nil && r.Interaction.ApprovedAt != nil && review == forge.ReviewApproved {
			when[r.Username] = *r.Interaction.ApprovedAt
		} else if r.Interaction != nil && r.Interaction.UpdatedAt != nil {
			when[r.Username] = *r.Interaction.UpdatedAt
		}
		if opinion != "" {
			out.Opinions = append(out.Opinions, forge.Opinion{Login: r.Username, State: opinion})
		}
	}
	for _, u := range approvedBy {
		if verdict[u] == forge.ReviewApproved {
			continue
		}
		if !slices.Contains(order, u) {
			order = append(order, u)
		}
		verdict[u] = forge.ReviewApproved
		out.Opinions = slices.DeleteFunc(out.Opinions, func(o forge.Opinion) bool { return o.Login == u })
		out.Opinions = append(out.Opinions, forge.Opinion{Login: u, State: forge.ReviewApproved})
	}
	for _, u := range order {
		out.Reviews = append(out.Reviews, forge.Review{ID: pr + "@" + u, Author: u, State: verdict[u], Submitted: when[u]})
	}
	slices.SortStableFunc(out.Reviews, func(a, b forge.Review) int { return a.Submitted.Compare(b.Submitted) })
	out.Decision = decisionOf(status, out.Opinions, deref(required), deref(left))
	return out
}

func decisionOf(status string, opinions []forge.Opinion, required, left int) string {
	changes := slices.ContainsFunc(opinions, func(o forge.Opinion) bool { return o.State == forge.ReviewChangesRequested })
	switch {
	case changes || status == "REQUESTED_CHANGES":
		return forge.DecisionChangesRequested
	case status == "NOT_APPROVED" || left > 0:
		return forge.DecisionReviewRequired
	case required > 0:
		return forge.DecisionApproved
	}
	return ""
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
