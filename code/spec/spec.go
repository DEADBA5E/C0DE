package spec

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
)

var Analyzer = &analysis.Analyzer{
	Doc:  "require Test/group/case hierarchies with table-driven cases",
	Name: "spec",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	reports, report := 0, pass.Report
	pass.Report = func(d analysis.Diagnostic) {
		reports++
		report(d)
	}
	defer func() { pass.Report = report }()
	guards := map[*ast.CallExpr]bool{}
	for _, file := range testFiles(pass) {
		for _, decl := range file.Decls {
			fn, sig := testFunction(pass, decl)
			if fn == nil {
				continue
			}
			before := reports
			check(pass, fn.Body, sig.Params().At(0), 0, guards)
			if reports != before {
				continue
			}
			if _, err := testSpec(pass, fn, sig); err != nil {
				pass.Reportf(err.pos, "%v", err)
			}
		}
	}
	for _, file := range testFiles(pass) {
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && isShort(pass, call) && !guards[call] {
				pass.Reportf(call.Pos(), "spec: testing.Short is only allowed as the first statement of a Test or group: if testing.Short() { t.Skip(reason) }")
			}
			return true
		})
	}
	return nil, nil
}

func testFiles(pass *analysis.Pass) []*ast.File {
	var files []*ast.File
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, "_test.go") {
			files = append(files, file)
		}
	}
	return files
}

func isShort(pass *analysis.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "testing" && fn.Name() == "Short"
}

func shortGuard(pass *analysis.Pass, body *ast.BlockStmt, receiver types.Object) *ast.CallExpr {
	if len(body.List) == 0 {
		return nil
	}
	stmt, ok := body.List[0].(*ast.IfStmt)
	if !ok || stmt.Init != nil || stmt.Else != nil || len(stmt.Body.List) != 1 {
		return nil
	}
	cond, ok := stmt.Cond.(*ast.CallExpr)
	if !ok || len(cond.Args) != 0 || !isShort(pass, cond) {
		return nil
	}
	expr, ok := stmt.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return nil
	}
	skip, ok := expr.X.(*ast.CallExpr)
	if !ok || len(skip.Args) == 0 {
		return nil
	}
	sel, ok := skip.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Skip" {
		return nil
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || pass.TypesInfo.ObjectOf(id) != receiver {
		return nil
	}
	return cond
}

func testName(name string) bool {
	if !strings.HasPrefix(name, "Test") {
		return false
	}
	r, _ := utf8.DecodeRuneInString(strings.TrimPrefix(name, "Test"))
	return !unicode.IsLower(r)
}

func testingT(t types.Type) bool {
	ptr, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "testing" && named.Obj().Name() == "T"
}

// ! Nested function bodies are their own level and are not searched here.
type subtest struct {
	call        *ast.CallExpr
	conditional bool
	inLoop      bool
	loops       []*ast.RangeStmt
}

func subtests(pass *analysis.Pass, body *ast.BlockStmt, receiver types.Object) []subtest {
	var result []subtest
	var visit func(ast.Node, []*ast.RangeStmt, bool, bool)
	visit = func(node ast.Node, loops []*ast.RangeStmt, inLoop, conditional bool) {
		ast.Inspect(node, func(n ast.Node) bool {
			switch n := n.(type) {
			case nil, *ast.FuncLit:
				return false
			case *ast.RangeStmt:
				visit(n.Body, append(append([]*ast.RangeStmt(nil), loops...), n), true, conditional)
				return false
			case *ast.ForStmt:
				visit(n.Body, loops, true, true)
				return false
			case *ast.IfStmt:
				visit(n.Body, loops, inLoop, true)
				if n.Else != nil {
					visit(n.Else, loops, inLoop, true)
				}
				return false
			case *ast.SwitchStmt:
				visit(n.Body, loops, inLoop, true)
				return false
			case *ast.TypeSwitchStmt:
				visit(n.Body, loops, inLoop, true)
				return false
			case *ast.SelectStmt:
				visit(n.Body, loops, inLoop, true)
				return false
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Run" {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || pass.TypesInfo.ObjectOf(id) != receiver {
					return true
				}
				result = append(result, subtest{call: n, conditional: conditional, inLoop: inLoop, loops: loops})
				return false
			}
			return true
		})
	}
	visit(body, nil, false, false)
	return result
}

func check(pass *analysis.Pass, body *ast.BlockStmt, receiver types.Object, depth int, guards map[*ast.CallExpr]bool) {
	if depth < 2 {
		if guard := shortGuard(pass, body, receiver); guard != nil {
			guards[guard] = true
		}
	}
	children := subtests(pass, body, receiver)
	for _, child := range children {
		call := child.call
		if depth >= 2 {
			pass.Reportf(call.Pos(), "spec: cases must be leaves; expected Test/group/case")
			continue
		}
		if len(call.Args) != 2 {
			continue
		}
		if depth == 0 {
			value := pass.TypesInfo.Types[call.Args[0]].Value
			if child.inLoop || value == nil || value.Kind() != constant.String || constant.StringVal(value) == "" {
				pass.Reportf(call.Pos(), "spec: groups must be explicit subtests with non-empty constant names outside loops")
			} else if child.conditional {
				pass.Reportf(call.Pos(), "spec: groups must run unconditionally; use if testing.Short() { t.Skip(reason) } inside the group to skip it")
			}
		}
		if depth == 1 && child.conditional {
			pass.Reportf(call.Pos(), "spec: cases must run unconditionally in their table loop; put the condition inside the case")
			continue
		}
		callback, ok := call.Args[1].(*ast.FuncLit)
		if !ok {
			pass.Reportf(call.Pos(), "spec: subtests must use inline func(t *testing.T) callbacks")
			continue
		}
		if depth == 1 && !tableName(pass, call.Args[0], child.loops) {
			pass.Reportf(call.Pos(), "spec: cases must run in a slice, array, or map table loop and use a table-derived name")
		}
		signature, ok := pass.TypesInfo.TypeOf(callback).(*types.Signature)
		if ok && signature.Params().Len() == 1 {
			check(pass, callback.Body, signature.Params().At(0), depth+1, guards)
		}
	}
	if len(children) == 0 && depth < 2 {
		message := "spec: tests must contain group subtests (Test/group/case)"
		if depth == 1 {
			message = "spec: groups must contain table-driven case subtests (Test/group/case)"
		}
		pass.Reportf(body.Lbrace, "%s", message)
	}
}

func tableName(pass *analysis.Pass, name ast.Expr, loops []*ast.RangeStmt) bool {
	for _, loop := range loops {
		typ := pass.TypesInfo.TypeOf(loop.X)
		if typ == nil {
			continue
		}
		underlying := typ.Underlying()
		if ptr, ok := underlying.(*types.Pointer); ok {
			underlying = ptr.Elem().Underlying()
		}
		switch underlying.(type) {
		case *types.Slice, *types.Array, *types.Map:
		default:
			continue
		}
		for _, variable := range []ast.Expr{loop.Key, loop.Value} {
			id, ok := variable.(*ast.Ident)
			if !ok || id.Name == "_" {
				continue
			}
			obj := pass.TypesInfo.ObjectOf(id)
			found := false
			ast.Inspect(name, func(n ast.Node) bool {
				if used, ok := n.(*ast.Ident); ok && obj != nil && pass.TypesInfo.ObjectOf(used) == obj {
					found = true
				}
				return true
			})
			if found {
				return true
			}
		}
	}
	return false
}

func testFunction(pass *analysis.Pass, decl ast.Decl) (*ast.FuncDecl, *types.Signature) {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok || fn.Recv != nil || fn.Body == nil || !testName(fn.Name.Name) {
		return nil, nil
	}
	sig, ok := pass.TypesInfo.TypeOf(fn.Name).(*types.Signature)
	if !ok || sig.Params().Len() != 1 || sig.Results().Len() != 0 || !testingT(sig.Params().At(0).Type()) {
		return nil, nil
	}
	return fn, sig
}
