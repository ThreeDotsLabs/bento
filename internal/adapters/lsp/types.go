package lsp

import (
	"bytes"
	"encoding/json"
)

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

type locationLink struct {
	OriginSelectionRange *Range `json:"originSelectionRange,omitempty"`
	TargetURI            string `json:"targetUri"`
	TargetRange          Range  `json:"targetRange"`
	TargetSelectionRange Range  `json:"targetSelectionRange"`
}

type WorkspaceFolder struct {
	URI  string `json:"uri"`
	Name string `json:"name"`
}

type ContentChange struct {
	Range *Range `json:"range,omitempty"`
	Text  string `json:"text"`
}

const (
	FileCreated = 1
	FileChanged = 2
	FileDeleted = 3
)

type FileEvent struct {
	URI  string `json:"uri"`
	Type int    `json:"type"`
}

const (
	SeverityError       = 1
	SeverityWarning     = 2
	SeverityInformation = 3
	SeverityHint        = 4
)

type Diagnostic struct {
	Range    Range           `json:"range"`
	Severity int             `json:"severity,omitempty"`
	Code     json.RawMessage `json:"code,omitempty"`
	Source   string          `json:"source,omitempty"`
	Message  string          `json:"message"`
}

type MarkupContent struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type Hover struct {
	Contents MarkupContent `json:"contents"`
	Range    *Range        `json:"range,omitempty"`
}

const (
	SymbolFile          = 1
	SymbolModule        = 2
	SymbolNamespace     = 3
	SymbolPackage       = 4
	SymbolClass         = 5
	SymbolMethod        = 6
	SymbolProperty      = 7
	SymbolField         = 8
	SymbolConstructor   = 9
	SymbolEnum          = 10
	SymbolInterface     = 11
	SymbolFunction      = 12
	SymbolVariable      = 13
	SymbolConstant      = 14
	SymbolStruct        = 23
	SymbolTypeParameter = 26
)

type DocumentSymbol struct {
	Name           string           `json:"name"`
	Detail         string           `json:"detail,omitempty"`
	Kind           int              `json:"kind"`
	Range          Range            `json:"range"`
	SelectionRange Range            `json:"selectionRange"`
	Children       []DocumentSymbol `json:"children,omitempty"`
}

type SymbolInformation struct {
	Name          string   `json:"name"`
	Kind          int      `json:"kind"`
	Location      Location `json:"location"`
	ContainerName string   `json:"containerName,omitempty"`
}

type SelectionRange struct {
	Range  Range           `json:"range"`
	Parent *SelectionRange `json:"parent,omitempty"`
}

type SemanticTokens struct {
	ResultID string `json:"resultId,omitempty"`
	Data     []int  `json:"data"`
}

type SemanticTokensLegend struct {
	TokenTypes     []string `json:"tokenTypes"`
	TokenModifiers []string `json:"tokenModifiers"`
}

type TypeHierarchyItem struct {
	Name           string          `json:"name"`
	Kind           int             `json:"kind"`
	Detail         string          `json:"detail,omitempty"`
	URI            string          `json:"uri"`
	Range          Range           `json:"range"`
	SelectionRange Range           `json:"selectionRange"`
	Raw            json.RawMessage `json:"-"`
}

func (t *TypeHierarchyItem) UnmarshalJSON(b []byte) error {
	type plain TypeHierarchyItem
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*t = TypeHierarchyItem(p)
	t.Raw = append(json.RawMessage(nil), b...)
	return nil
}

func (t TypeHierarchyItem) MarshalJSON() ([]byte, error) {
	if len(t.Raw) > 0 {
		return t.Raw, nil
	}
	type plain TypeHierarchyItem
	return json.Marshal(plain(t))
}

type TextEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}

type FormattingOptions struct {
	TabSize      int  `json:"tabSize"`
	InsertSpaces bool `json:"insertSpaces"`
}

type Provider bool

func (p *Provider) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	*p = Provider(!bytes.Equal(b, []byte("false")) && !bytes.Equal(b, []byte("null")))
	return nil
}

type ServerCapabilities struct {
	PositionEncoding        string          `json:"positionEncoding,omitempty"`
	TextDocumentSync        json.RawMessage `json:"textDocumentSync,omitempty"`
	HoverProvider           Provider        `json:"hoverProvider"`
	DefinitionProvider      Provider        `json:"definitionProvider"`
	TypeDefinitionProvider  Provider        `json:"typeDefinitionProvider"`
	ImplementationProvider  Provider        `json:"implementationProvider"`
	ReferencesProvider      Provider        `json:"referencesProvider"`
	DocumentSymbolProvider  Provider        `json:"documentSymbolProvider"`
	WorkspaceSymbolProvider Provider        `json:"workspaceSymbolProvider"`
	SelectionRangeProvider  Provider        `json:"selectionRangeProvider"`
	FormattingProvider      Provider        `json:"documentFormattingProvider"`
	RangeFormattingProvider Provider        `json:"documentRangeFormattingProvider"`
	TypeHierarchyProvider   Provider        `json:"typeHierarchyProvider"`
	SemanticTokensProvider  *struct {
		Legend SemanticTokensLegend `json:"legend"`
		Full   json.RawMessage      `json:"full,omitempty"`
	} `json:"semanticTokensProvider,omitempty"`
	ServerName    string `json:"-"`
	ServerVersion string `json:"-"`
}

func (s ServerCapabilities) Legend() SemanticTokensLegend {
	if s.SemanticTokensProvider == nil {
		return SemanticTokensLegend{}
	}
	return s.SemanticTokensProvider.Legend
}

type InitParams struct {
	RootURI               string
	Folders               []WorkspaceFolder
	InitializationOptions any
	Settings              any
}

type ResponseError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *ResponseError) Error() string { return e.Message }

const (
	CodeMethodNotFound   = -32601
	CodeRequestCancelled = -32800
	CodeContentModified  = -32801
)
