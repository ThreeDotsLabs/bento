package github

import (
	"context"
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const whyQuery = `query($ids:[ID!]!){nodes(ids:$ids){... on CheckRun{id title
  steps(first:100){nodes{name conclusion}}
  annotations(first:30){nodes{annotationLevel message}}}}}`

type whyStep struct {
	Name       string `json:"name"`
	Conclusion string `json:"conclusion"`
}

type whyAnnotation struct {
	Level   string `json:"annotationLevel"`
	Message string `json:"message"`
}

var exitCode = regexp.MustCompile(`^Process completed with exit code \d+\.?$`)

func whyFailed(title string, steps []whyStep, notes []whyAnnotation) string {
	var parts []string
	for _, s := range steps {
		if s.Conclusion == "FAILURE" {
			parts = append(parts, s.Name)
			break
		}
	}
	for _, a := range notes {
		if a.Level != "FAILURE" {
			continue
		}
		line := firstLine(a.Message)
		if line == "" || exitCode.MatchString(line) {
			continue
		}
		parts = append(parts, line)
		break
	}
	if len(parts) == 0 {
		return firstLine(title)
	}
	return strings.Join(parts, " · ")
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

func (c *Client) failureReasons(ctx context.Context, ids []string) (map[string]string, error) {
	var out struct {
		Nodes []*struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Steps struct {
				Nodes []whyStep `json:"nodes"`
			} `json:"steps"`
			Annotations struct {
				Nodes []whyAnnotation `json:"nodes"`
			} `json:"annotations"`
		} `json:"nodes"`
	}
	if err := c.GraphQL(ctx, whyQuery, map[string]any{"ids": ids}, &out); err != nil {
		return nil, err
	}
	why := make(map[string]string, len(out.Nodes))
	for _, n := range out.Nodes {
		if n == nil {
			continue
		}
		if w := whyFailed(n.Title, n.Steps.Nodes, n.Annotations.Nodes); w != "" {
			why[n.ID] = w
		}
	}
	return why, nil
}

func (c *Client) explainFailures(ctx context.Context, d *forge.Detail) {
	var ids []string
	for _, cs := range [][]forge.Check{d.Checks, d.MergeChecks} {
		for _, ch := range cs {
			if ch.ID != "" && forge.CheckOutcome(ch) == "FAILURE" {
				ids = append(ids, ch.ID)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	why, err := c.failureReasons(ctx, ids)
	if err != nil {
		return
	}
	for _, cs := range [][]forge.Check{d.Checks, d.MergeChecks} {
		for i := range cs {
			cs[i].Why = why[cs[i].ID]
		}
	}
}
