package lang

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// Said is one string of the server's own code that may reach a person.
type Said struct {
	File string
	Line int
	Text string
	Call string // the function it is handed to, as written: "errors.New"
}

// GoStrings lists the strings of a Go file, without the ones that only go to
// the log.
func GoStrings(name string, src []byte) ([]Said, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		return nil, err
	}
	var out []Said
	var walk func(n ast.Node, call string)
	walk = func(n ast.Node, call string) {
		ast.Inspect(n, func(m ast.Node) bool {
			switch x := m.(type) {
			case *ast.CallExpr:
				c := callee(x.Fun)
				if strings.HasPrefix(c, "log.") {
					return false
				}
				walk(x.Fun, call)
				for _, a := range x.Args {
					walk(a, c)
				}
				return false
			case *ast.BasicLit:
				if x.Kind == token.STRING {
					if s, err := strconv.Unquote(x.Value); err == nil {
						out = append(out, Said{File: name, Line: fset.Position(x.Pos()).Line, Text: s, Call: call})
					}
				}
			case *ast.ImportSpec, *ast.Field:
				if f, ok := m.(*ast.Field); ok && f.Tag != nil {
					if f.Type != nil {
						walk(f.Type, call)
					}
					return false
				}
				if _, ok := m.(*ast.ImportSpec); ok {
					return false
				}
			}
			return true
		})
	}
	walk(f, "")
	return out, nil
}

func callee(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return id.Name + "." + x.Sel.Name
		}
		return x.Sel.Name
	}
	return ""
}
