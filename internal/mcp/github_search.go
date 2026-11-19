package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

const ReachArg = "reach"

const (
	ReachPublic = "public"
	ReachAll    = "all"
)

const reachDescription = `Where to search, required by bento. "public": public repositories only; runs without asking (results from private repositories are left out). An owner ("ThreeDotsLabs") or one repository ("ThreeDotsLabs/watermill"): only there, and that repository's permissions decide. "all": every repository the user can open, private ones included; asks the user first. Prefer "public", or name the owner or repository.`

var searchTools = map[string]bool{"search_code": true, "search_issues": true, "search_pull_requests": true, "search_repositories": true}

func SearchTool(name string) bool { return searchTools[name] }

var (
	ownerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)
	repoName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)
	qualified = regexp.MustCompile(`(?:^|\s)(?:repo|org|user):\S+`)
)

type Searched struct {
	Reach     string
	Args      json.RawMessage
	Qualified bool
}

func TakeReach(args json.RawMessage) Searched {
	var a map[string]json.RawMessage
	if json.Unmarshal(args, &a) != nil {
		return Searched{Args: args}
	}
	var reach, query string
	_ = json.Unmarshal(a[ReachArg], &reach)
	_ = json.Unmarshal(a["query"], &query)
	delete(a, ReachArg)
	reach = strings.TrimSpace(reach)
	out := Searched{Reach: reach, Qualified: qualified.MatchString(query)}
	switch {
	case reach == ReachPublic, reach == ReachAll:
	case repoName.MatchString(reach) && !out.Qualified:
		query += " repo:" + reach
	case ownerName.MatchString(reach) && !out.Qualified:
		query += " user:" + reach
	case out.Qualified:
	default:
		out.Reach = ""
	}
	if q, err := json.Marshal(strings.TrimSpace(query)); err == nil && query != "" {
		a["query"] = q
	}
	out.Args, _ = json.Marshal(a)
	return out
}

func WithReach(result json.RawMessage) json.RawMessage {
	var r map[string]json.RawMessage
	if json.Unmarshal(result, &r) != nil {
		return result
	}
	var tools []map[string]json.RawMessage
	if json.Unmarshal(r["tools"], &tools) != nil {
		return result
	}
	for i, t := range tools {
		var name string
		_ = json.Unmarshal(t["name"], &name)
		if !SearchTool(name) {
			continue
		}
		var schema map[string]json.RawMessage
		if json.Unmarshal(t["inputSchema"], &schema) != nil || schema == nil {
			schema = map[string]json.RawMessage{"type": json.RawMessage(`"object"`)}
		}
		var props map[string]json.RawMessage
		_ = json.Unmarshal(schema["properties"], &props)
		if props == nil {
			props = map[string]json.RawMessage{}
		}
		props[ReachArg], _ = json.Marshal(map[string]string{"type": "string", "description": reachDescription})
		schema["properties"], _ = json.Marshal(props)
		var required []string
		_ = json.Unmarshal(schema["required"], &required)
		if !strings.Contains(","+strings.Join(required, ",")+",", ","+ReachArg+",") {
			required = append(required, ReachArg)
		}
		schema["required"], _ = json.Marshal(required)
		tools[i]["inputSchema"], _ = json.Marshal(schema)
	}
	r["tools"], _ = json.Marshal(tools)
	out, err := json.Marshal(r)
	if err != nil {
		return result
	}
	return out
}

type Visibility func(ctx context.Context, repo string) (private, ok bool)

type Found struct {
	Private map[string]int
	Public  int
	Repos   int
}

var ErrNotReadable = errors.New("bento couldn't read which repositories the results are from")

type searchAnswer struct {
	result  map[string]json.RawMessage
	content []map[string]json.RawMessage
	text    map[string]json.RawMessage
	items   []map[string]json.RawMessage
}

func readSearch(result json.RawMessage) (*searchAnswer, error) {
	s := &searchAnswer{}
	if json.Unmarshal(result, &s.result) != nil || json.Unmarshal(s.result["content"], &s.content) != nil || len(s.content) == 0 {
		return nil, ErrNotReadable
	}
	var text string
	if json.Unmarshal(s.content[0]["text"], &text) != nil {
		return nil, ErrNotReadable
	}
	if json.Unmarshal([]byte(text), &s.text) == nil && s.text != nil {
		if json.Unmarshal(s.text["items"], &s.items) != nil {
			return nil, ErrNotReadable
		}
		return s, nil
	}
	s.text = nil
	if json.Unmarshal([]byte(text), &s.items) != nil {
		return nil, ErrNotReadable
	}
	return s, nil
}

func itemRepo(it map[string]json.RawMessage) (repo string, private, said bool) {
	var full struct {
		FullName string `json:"full_name"`
		Private  *bool  `json:"private"`
	}
	if json.Unmarshal(it["repository"], &full) == nil && full.FullName != "" {
		if full.Private != nil {
			return full.FullName, *full.Private, true
		}
		return full.FullName, false, false
	}
	var url string
	if json.Unmarshal(it["repository_url"], &url) == nil && url != "" {
		if _, rest, ok := strings.Cut(url, "/repos/"); ok {
			return rest, false, false
		}
	}
	if json.Unmarshal(mustJSON(it), &full) == nil && full.FullName != "" {
		if full.Private != nil {
			return full.FullName, *full.Private, true
		}
		return full.FullName, false, false
	}
	return "", false, false
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func visibilityOf(ctx context.Context, it map[string]json.RawMessage, visible Visibility) (repo string, private, ok bool) {
	repo, private, said := itemRepo(it)
	switch {
	case repo == "":
		return "", false, false
	case said:
		return repo, private, true
	case visible == nil:
		return repo, false, false
	}
	private, ok = visible(ctx, repo)
	return repo, private, ok
}

func KeepPublic(ctx context.Context, result json.RawMessage, visible Visibility) (json.RawMessage, int, error) {
	s, err := readSearch(result)
	if err != nil {
		return nil, 0, err
	}
	var kept []map[string]json.RawMessage
	for _, it := range s.items {
		if _, private, ok := visibilityOf(ctx, it, visible); ok && !private {
			kept = append(kept, it)
		}
	}
	dropped := len(s.items) - len(kept)
	if kept == nil {
		kept = []map[string]json.RawMessage{}
	}
	var text []byte
	if s.text != nil {
		s.text["items"], _ = json.Marshal(kept)
		s.text["total_count"], _ = json.Marshal(len(kept))
		text, _ = json.Marshal(s.text)
	} else {
		text, _ = json.Marshal(kept)
	}
	s.content[0]["text"], _ = json.Marshal(string(text))
	if dropped > 0 {
		note, _ := json.Marshal(map[string]string{"type": "text", "text": LeftOutWords(dropped)})
		var block map[string]json.RawMessage
		_ = json.Unmarshal(note, &block)
		s.content = append(s.content, block)
	}
	s.result["content"], _ = json.Marshal(s.content)
	out, err := json.Marshal(s.result)
	if err != nil {
		return nil, 0, err
	}
	return out, dropped, nil
}

func LeftOutWords(n int) string {
	results := strconv.Itoa(n) + " results were"
	if n == 1 {
		results = "1 result was"
	}
	return "bento: " + results + " in private repositories and left out, as reach public asks. Search with reach all to include them: the user is asked first."
}

func FoundIn(ctx context.Context, result json.RawMessage, visible Visibility) (Found, bool) {
	s, err := readSearch(result)
	if err != nil {
		return Found{}, false
	}
	f := Found{Private: map[string]int{}}
	repos := map[string]bool{}
	for _, it := range s.items {
		repo, private, ok := visibilityOf(ctx, it, visible)
		if repo != "" {
			repos[repo] = true
		}
		switch {
		case ok && !private:
			f.Public++
		case repo != "":
			f.Private[repo]++
		}
	}
	f.Repos = len(repos)
	return f, true
}
