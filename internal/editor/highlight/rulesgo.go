package highlight

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"strings"
)

func goRules(toks []lexed, text string, wraps []goWrap) {
	kinds := goKinds(text, wraps)
	if len(kinds) == 0 {
		return
	}
	off := 0
	for i := range toks {
		t := &toks[i]
		if k, ok := kinds[off]; ok && isIdent(t.val) && (t.kind == Name || t.kind == Plain || t.kind == Function || t.kind == Type) {
			t.kind = k
		}
		off += len(t.val)
	}
}

type goWrap struct {
	pre, post string
	fields    bool
}

var goWraps = []goWrap{
	{"", "", false},
	{"package p\n", "", false},
	{"package p\n", "\n}", false},
	{"package p\ntype _ struct {\n", "\n}", true},
	{"package p\nfunc _() {\n", "\n}", false},
	{"package p\nfunc _() {\n", "\n}\n}", false},
}

var goMethodWraps = []goWrap{{"package p\nfunc ", "", false}}

func namedFields(f *ast.File) bool {
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || len(g.Specs) != 1 {
			return false
		}
		st, ok := g.Specs[0].(*ast.TypeSpec).Type.(*ast.StructType)
		if !ok {
			return false
		}
		for _, field := range st.Fields.List {
			if len(field.Names) == 0 {
				return false
			}
		}
	}
	return true
}

func goKinds(text string, wraps []goWrap) map[int]Kind {
	for _, w := range wraps {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "", w.pre+text+w.post, parser.SkipObjectResolution)
		own := w.pre == ""
		if !f.Package.IsValid() || err != nil && !own || w.fields && !namedFields(f) {
			continue
		}
		g := goMarks{tf: fset.File(f.Pos()), skip: len(w.pre), size: len(text), kinds: map[int]Kind{}}
		g.file(f, own)
		return g.kinds
	}
	return nil
}

type goMarks struct {
	tf             *token.File
	skip           int
	size           int
	kinds          map[int]Kind
	imports, types map[string]bool
}

func (g *goMarks) mark(id *ast.Ident, k Kind) {
	if id == nil || id.Name == "_" || !id.Pos().IsValid() {
		return
	}
	off := g.tf.Offset(id.Pos()) - g.skip
	if off >= 0 && off < g.size {
		g.kinds[off] = k
	}
}

func (g *goMarks) file(f *ast.File, own bool) {
	if own {
		g.mark(f.Name, Namespace)
	}
	g.imports, g.types = map[string]bool{}, map[string]bool{}
	for _, im := range f.Imports {
		if im.Name != nil {
			g.mark(im.Name, Namespace)
			g.imports[im.Name.Name] = true
			continue
		}
		g.imports[importName(strings.Trim(im.Path.Value, "\"`"))] = true
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if ts, ok := n.(*ast.TypeSpec); ok {
			g.types[ts.Name.Name] = true
		}
		return true
	})
	ast.Inspect(f, g.node)
}

var majorVersion = regexp.MustCompile(`^v[0-9]+$|\.v[0-9]+$`)

func importName(p string) string {
	base := path.Base(p)
	if majorVersion.MatchString(base) && strings.HasPrefix(base, "v") {
		base = path.Base(path.Dir(p))
	}
	base = majorVersion.ReplaceAllString(base, "")
	return strings.TrimPrefix(base, "go-")
}

func (g *goMarks) node(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.GenDecl:
		if n.Tok == token.CONST {
			for _, s := range n.Specs {
				for _, name := range s.(*ast.ValueSpec).Names {
					g.mark(name, Constant)
				}
			}
		}
	case *ast.ValueSpec:
		g.typ(n.Type)
	case *ast.TypeSpec:
		g.mark(n.Name, Type)
		g.typeParams(n.TypeParams)
		g.typ(n.Type)
	case *ast.FuncDecl:
		g.mark(n.Name, Function)
	case *ast.FuncType:
		g.typeParams(n.TypeParams)
	case *ast.InterfaceType:
		for _, m := range n.Methods.List {
			if _, ok := m.Type.(*ast.FuncType); ok {
				for _, name := range m.Names {
					g.mark(name, Function)
				}
			}
		}
	case *ast.Field:
		g.typ(n.Type)
	case *ast.CompositeLit:
		g.typ(n.Type)
	case *ast.TypeAssertExpr:
		g.typ(n.Type)
	case *ast.CallExpr:
		g.call(n)
	case *ast.SelectorExpr:
		if x, ok := n.X.(*ast.Ident); ok && g.imports[x.Name] {
			g.mark(x, Namespace)
		}
	}
	return true
}

func (g *goMarks) typeParams(l *ast.FieldList) {
	if l == nil {
		return
	}
	for _, f := range l.List {
		for _, name := range f.Names {
			g.mark(name, Type)
		}
	}
}

func (g *goMarks) call(c *ast.CallExpr) {
	fun := c.Fun
	if ix, ok := fun.(*ast.IndexExpr); ok {
		fun = ix.X
	}
	switch f := fun.(type) {
	case *ast.Ident:
		switch {
		case g.types[f.Name]:
			g.mark(f, Type)
		case (f.Name == "make" || f.Name == "new") && len(c.Args) > 0:
			g.typ(c.Args[0])
		default:
			g.mark(f, Function)
		}
	case *ast.SelectorExpr:
		g.mark(f.Sel, Function)
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType:
		g.typ(f)
	case *ast.ParenExpr:
		if _, ok := f.X.(*ast.StarExpr); ok {
			g.typ(f)
		}
	}
}

func (g *goMarks) typ(e ast.Expr) {
	switch e := e.(type) {
	case *ast.Ident:
		g.mark(e, Type)
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok {
			g.mark(x, Namespace)
		}
		g.mark(e.Sel, Type)
	case *ast.StarExpr:
		g.typ(e.X)
	case *ast.ArrayType:
		g.typ(e.Elt)
	case *ast.MapType:
		g.typ(e.Key)
		g.typ(e.Value)
	case *ast.ChanType:
		g.typ(e.Value)
	case *ast.Ellipsis:
		g.typ(e.Elt)
	case *ast.ParenExpr:
		g.typ(e.X)
	case *ast.IndexExpr:
		g.typ(e.X)
		g.typ(e.Index)
	case *ast.IndexListExpr:
		g.typ(e.X)
		for _, ix := range e.Indices {
			g.typ(ix)
		}
	case *ast.UnaryExpr:
		g.typ(e.X)
	case *ast.BinaryExpr:
		g.typ(e.X)
		g.typ(e.Y)
	}
}
