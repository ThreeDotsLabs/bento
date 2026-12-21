package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/docs"
)

const maxDocsRead = 28_000

type searchDocsArgs struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

type readDocsArgs struct {
	Page    string `json:"page"`
	Section string `json:"section"`
}

type listDocsArgs struct {
	Folder string `json:"folder"`
}

type docsRead struct {
	Page     string         `json:"page"`
	Title    string         `json:"title"`
	Kind     string         `json:"kind"`
	URL      string         `json:"url"`
	Section  string         `json:"section,omitempty"`
	Markdown string         `json:"markdown"`
	Outline  []docs.Outline `json:"outline,omitempty"`
	Note     string         `json:"note,omitempty"`
}

type docsPage struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Kind        string         `json:"kind"`
	Description string         `json:"description,omitempty"`
	URL         string         `json:"url"`
	Sections    []docs.Outline `json:"sections,omitempty"`
}

func docsTool(lib *docs.Library, tool string, raw json.RawMessage) (any, error) {
	switch tool {
	case "search_docs":
		var a searchDocsArgs
		if err := decode(raw, &a); err != nil {
			return nil, err
		}
		return lib.Search(a.Query, a.Limit)
	case "read_docs":
		var a readDocsArgs
		if err := decode(raw, &a); err != nil {
			return nil, err
		}
		return readDocs(lib, a)
	case "list_docs":
		var a listDocsArgs
		if err := decode(raw, &a); err != nil {
			return nil, err
		}
		return listDocs(lib, a.Folder)
	}
	return nil, fmt.Errorf("%s is no docs tool", tool)
}

func readDocs(lib *docs.Library, a readDocsArgs) (docsRead, error) {
	p, anchor, err := lib.Page(a.Page)
	if err != nil {
		return docsRead{}, notThere(err)
	}
	if a.Section != "" {
		anchor = a.Section
	}
	out := docsRead{Page: p.ID, Title: p.Title, Kind: p.Kind, URL: p.URL}
	if anchor == "" {
		out.Markdown = p.Markdown
		if len(out.Markdown) > maxDocsRead {
			out.Markdown = p.Text(0)
			out.Outline = p.Outline(3)
			out.Note = fmt.Sprintf("The page is too long to send whole (%d KB): this is its start; read a section with section, by its anchor.", len(p.Markdown)/1000)
		}
		return out, nil
	}
	i, err := p.Section(anchor)
	if err != nil {
		return docsRead{}, notThere(err)
	}
	s := p.Sections[i]
	out.Section = s.Heading
	if s.Anchor != "" {
		out.URL = p.URL + "#" + s.Anchor
	}
	out.Markdown = p.Text(i)
	if len(out.Markdown) > maxDocsRead {
		out.Markdown = strings.TrimSpace("## " + s.Heading + "\n\n" + s.Own)
		out.Outline = p.OutlineUnder(i)
		out.Note = "The section is too long to send whole: this is its own text; read a section under it by its anchor."
	}
	return out, nil
}

func listDocs(lib *docs.Library, folder string) (map[string]any, error) {
	pages := lib.Under(folder)
	if len(pages) == 0 {
		return nil, notThere(fmt.Errorf("bento's docs have no pages under %q: the folders are start, use-cases, guides, how-it-works and reference", folder))
	}
	out := make([]docsPage, 0, len(pages))
	for _, p := range pages {
		out = append(out, docsPage{ID: p.ID, Title: p.Title, Kind: p.Kind, Description: p.Description, URL: p.URL, Sections: p.Outline(2)})
	}
	return map[string]any{"pages": out}, nil
}
