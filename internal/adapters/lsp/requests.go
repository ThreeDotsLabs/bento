package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

var (
	SemanticTokenTypes = []string{
		"namespace", "type", "class", "enum", "interface", "struct", "typeParameter",
		"parameter", "variable", "property", "enumMember", "event", "function", "method",
		"macro", "keyword", "modifier", "comment", "string", "number", "regexp",
		"operator", "decorator", "label",
	}
	SemanticTokenModifiers = []string{
		"declaration", "definition", "readonly", "static", "deprecated", "abstract",
		"async", "modification", "documentation", "defaultLibrary",
		"array", "bool", "chan", "format", "interface", "map", "number", "pointer",
		"signature", "slice", "string", "struct", "shadowing",
	}
)

func clientCapabilities() map[string]any {
	linkSupport := map[string]any{"linkSupport": true}
	return map[string]any{
		"general": map[string]any{"positionEncodings": []string{"utf-16"}},
		"workspace": map[string]any{
			"workspaceFolders": true,
			"configuration":    true,
			"didChangeWatchedFiles": map[string]any{
				"dynamicRegistration":    true,
				"relativePatternSupport": true,
			},
			"symbol": map[string]any{},
		},
		"textDocument": map[string]any{
			"synchronization":    map[string]any{"didSave": true},
			"hover":              map[string]any{"contentFormat": []string{"markdown", "plaintext"}},
			"definition":         linkSupport,
			"typeDefinition":     linkSupport,
			"implementation":     linkSupport,
			"references":         map[string]any{},
			"documentSymbol":     map[string]any{"hierarchicalDocumentSymbolSupport": true},
			"selectionRange":     map[string]any{},
			"formatting":         map[string]any{},
			"rangeFormatting":    map[string]any{},
			"typeHierarchy":      map[string]any{},
			"publishDiagnostics": map[string]any{"versionSupport": true},
			"semanticTokens": map[string]any{
				"requests":                map[string]any{"full": true},
				"tokenTypes":              SemanticTokenTypes,
				"tokenModifiers":          SemanticTokenModifiers,
				"formats":                 []string{"relative"},
				"overlappingTokenSupport": false,
				"multilineTokenSupport":   false,
			},
		},
		"window": map[string]any{
			"workDoneProgress": true,
			"showMessage":      map[string]any{"messageActionItem": map[string]any{"additionalPropertiesSupport": false}},
		},
		"experimental": map[string]any{"serverStatusNotification": true},
	}
}

func (c *Client) Initialize(ctx context.Context, p InitParams) (ServerCapabilities, error) {
	c.mu.Lock()
	c.settings = p.Settings
	c.folders = append([]WorkspaceFolder{}, p.Folders...)
	c.mu.Unlock()
	params := map[string]any{
		"processId":             os.Getpid(),
		"clientInfo":            map[string]string{"name": "bento"},
		"rootUri":               nullIfEmpty(p.RootURI),
		"workspaceFolders":      p.Folders,
		"capabilities":          clientCapabilities(),
		"initializationOptions": p.InitializationOptions,
	}
	var reply struct {
		Capabilities ServerCapabilities `json:"capabilities"`
		ServerInfo   struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := c.call(ctx, "initialize", params, &reply); err != nil {
		return ServerCapabilities{}, err
	}
	caps := reply.Capabilities
	caps.ServerName, caps.ServerVersion = reply.ServerInfo.Name, reply.ServerInfo.Version
	c.mu.Lock()
	c.legend = caps.Legend()
	c.mu.Unlock()
	if err := c.notify("initialized", map[string]any{}); err != nil {
		return ServerCapabilities{}, err
	}
	return caps, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (c *Client) Legend() SemanticTokensLegend {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.legend
}

type docID struct {
	URI string `json:"uri"`
}

func (c *Client) DidOpen(uri, languageID string, version int, text string) error {
	return c.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "languageId": languageID, "version": version, "text": text,
	}})
}

func (c *Client) DidChange(uri string, version int, changes []ContentChange) error {
	return c.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": version},
		"contentChanges": changes,
	})
}

func (c *Client) DidClose(uri string) error {
	return c.notify("textDocument/didClose", map[string]any{"textDocument": docID{uri}})
}

func (c *Client) DidSave(uri string, text *string) error {
	p := map[string]any{"textDocument": docID{uri}}
	if text != nil {
		p["text"] = *text
	}
	return c.notify("textDocument/didSave", p)
}

func (c *Client) DidChangeWatchedFiles(changes []FileEvent) error {
	return c.notify("workspace/didChangeWatchedFiles", map[string]any{"changes": changes})
}

func (c *Client) DidChangeWorkspaceFolders(added, removed []WorkspaceFolder) error {
	c.mu.Lock()
	gone := map[string]bool{}
	for _, f := range removed {
		gone[f.URI] = true
	}
	kept := c.folders[:0]
	for _, f := range c.folders {
		if !gone[f.URI] {
			kept = append(kept, f)
		}
	}
	c.folders = append(kept, added...)
	c.mu.Unlock()
	if added == nil {
		added = []WorkspaceFolder{}
	}
	if removed == nil {
		removed = []WorkspaceFolder{}
	}
	return c.notify("workspace/didChangeWorkspaceFolders", map[string]any{
		"event": map[string]any{"added": added, "removed": removed},
	})
}

type positionParams struct {
	TextDocument docID    `json:"textDocument"`
	Position     Position `json:"position"`
}

func (c *Client) locations(ctx context.Context, method, uri string, pos Position) ([]Location, error) {
	var raw json.RawMessage
	if err := c.call(ctx, method, positionParams{docID{uri}, pos}, &raw); err != nil {
		return nil, err
	}
	locs, err := decodeLocations(raw)
	if err != nil {
		return nil, fmt.Errorf("lsp: decoding the %s result: %w", method, err)
	}
	return locs, nil
}

func (c *Client) Definition(ctx context.Context, uri string, pos Position) ([]Location, error) {
	return c.locations(ctx, "textDocument/definition", uri, pos)
}

func (c *Client) TypeDefinition(ctx context.Context, uri string, pos Position) ([]Location, error) {
	return c.locations(ctx, "textDocument/typeDefinition", uri, pos)
}

func (c *Client) Implementation(ctx context.Context, uri string, pos Position) ([]Location, error) {
	return c.locations(ctx, "textDocument/implementation", uri, pos)
}

func (c *Client) References(ctx context.Context, uri string, pos Position, includeDeclaration bool) ([]Location, error) {
	params := map[string]any{
		"textDocument": docID{uri},
		"position":     pos,
		"context":      map[string]bool{"includeDeclaration": includeDeclaration},
	}
	var locs []Location
	if err := c.call(ctx, "textDocument/references", params, &locs); err != nil {
		return nil, err
	}
	return locs, nil
}

func decodeLocations(raw json.RawMessage) ([]Location, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	type either struct {
		Location
		locationLink
	}
	one := func(e either) Location {
		if e.TargetURI != "" {
			return Location{URI: e.TargetURI, Range: e.TargetSelectionRange}
		}
		return e.Location
	}
	if raw[0] == '{' {
		var e either
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, err
		}
		return []Location{one(e)}, nil
	}
	var list []either
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := make([]Location, 0, len(list))
	for _, e := range list {
		out = append(out, one(e))
	}
	return out, nil
}

func (c *Client) ClassFileContents(ctx context.Context, uri string) (string, error) {
	var text *string
	if err := c.call(ctx, "java/classFileContents", docID{uri}, &text); err != nil {
		return "", err
	}
	if text == nil {
		return "", nil
	}
	return *text, nil
}

func (c *Client) Hover(ctx context.Context, uri string, pos Position) (Hover, error) {
	var raw struct {
		Contents json.RawMessage `json:"contents"`
		Range    *Range          `json:"range"`
	}
	if err := c.call(ctx, "textDocument/hover", positionParams{docID{uri}, pos}, &raw); err != nil {
		return Hover{}, err
	}
	return Hover{Contents: decodeMarkup(raw.Contents), Range: raw.Range}, nil
}

func decodeMarkup(raw json.RawMessage) MarkupContent {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return MarkupContent{}
	}
	switch raw[0] {
	case '"':
		var s string
		_ = json.Unmarshal(raw, &s)
		return MarkupContent{Kind: "markdown", Value: s}
	case '[':
		var parts []json.RawMessage
		_ = json.Unmarshal(raw, &parts)
		var values []string
		for _, p := range parts {
			if v := decodeMarkup(p).Value; v != "" {
				values = append(values, v)
			}
		}
		return MarkupContent{Kind: "markdown", Value: strings.Join(values, "\n\n")}
	}
	var m struct {
		Kind     string `json:"kind"`
		Language string `json:"language"`
		Value    string `json:"value"`
	}
	_ = json.Unmarshal(raw, &m)
	if m.Kind != "" {
		return MarkupContent{Kind: m.Kind, Value: m.Value}
	}
	return MarkupContent{Kind: "markdown", Value: "```" + m.Language + "\n" + m.Value + "\n```"}
}

func (c *Client) DocumentSymbol(ctx context.Context, uri string) ([]DocumentSymbol, error) {
	var raw []json.RawMessage
	if err := c.call(ctx, "textDocument/documentSymbol", map[string]any{"textDocument": docID{uri}}, &raw); err != nil {
		return nil, err
	}
	out := make([]DocumentSymbol, 0, len(raw))
	for _, r := range raw {
		var probe struct {
			Location *Location `json:"location"`
		}
		_ = json.Unmarshal(r, &probe)
		if probe.Location != nil {
			var si SymbolInformation
			if err := json.Unmarshal(r, &si); err != nil {
				return nil, fmt.Errorf("lsp: decoding a symbol: %w", err)
			}
			out = append(out, DocumentSymbol{Name: si.Name, Kind: si.Kind, Detail: si.ContainerName,
				Range: si.Location.Range, SelectionRange: si.Location.Range})
			continue
		}
		var ds DocumentSymbol
		if err := json.Unmarshal(r, &ds); err != nil {
			return nil, fmt.Errorf("lsp: decoding a symbol: %w", err)
		}
		out = append(out, ds)
	}
	return out, nil
}

func (c *Client) WorkspaceSymbol(ctx context.Context, query string) ([]SymbolInformation, error) {
	var out []SymbolInformation
	if err := c.call(ctx, "workspace/symbol", map[string]string{"query": query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) SelectionRange(ctx context.Context, uri string, positions []Position) ([]SelectionRange, error) {
	var out []SelectionRange
	params := map[string]any{"textDocument": docID{uri}, "positions": positions}
	if err := c.call(ctx, "textDocument/selectionRange", params, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) SemanticTokensFull(ctx context.Context, uri string) (SemanticTokens, error) {
	var out SemanticTokens
	err := c.call(ctx, "textDocument/semanticTokens/full", map[string]any{"textDocument": docID{uri}}, &out)
	return out, err
}

func (c *Client) PrepareTypeHierarchy(ctx context.Context, uri string, pos Position) ([]TypeHierarchyItem, error) {
	var out []TypeHierarchyItem
	err := c.call(ctx, "textDocument/prepareTypeHierarchy", positionParams{docID{uri}, pos}, &out)
	return out, err
}

func (c *Client) Supertypes(ctx context.Context, item TypeHierarchyItem) ([]TypeHierarchyItem, error) {
	var out []TypeHierarchyItem
	err := c.call(ctx, "typeHierarchy/supertypes", map[string]any{"item": item}, &out)
	return out, err
}

func (c *Client) Subtypes(ctx context.Context, item TypeHierarchyItem) ([]TypeHierarchyItem, error) {
	var out []TypeHierarchyItem
	err := c.call(ctx, "typeHierarchy/subtypes", map[string]any{"item": item}, &out)
	return out, err
}

func (c *Client) Formatting(ctx context.Context, uri string, opts FormattingOptions) ([]TextEdit, error) {
	var out []TextEdit
	err := c.call(ctx, "textDocument/formatting", map[string]any{"textDocument": docID{uri}, "options": opts}, &out)
	return out, err
}

func (c *Client) RangeFormatting(ctx context.Context, uri string, r Range, opts FormattingOptions) ([]TextEdit, error) {
	var out []TextEdit
	err := c.call(ctx, "textDocument/rangeFormatting", map[string]any{"textDocument": docID{uri}, "range": r, "options": opts}, &out)
	return out, err
}
