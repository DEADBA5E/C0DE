package sorted

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DEADBA5E/tools/code/generated"
	"golang.org/x/tools/go/analysis"
)

var Analyzer = &analysis.Analyzer{
	Doc:  "require lexicographically sorted struct fields, interface methods, keyed literals and package-level const and var blocks",
	Name: "sorted",
	Run:  run,
}

type item struct {
	end   token.Pos
	key   string
	rank  int
	start token.Pos
	text  func(src []byte, offset func(token.Pos) int) string
}

var effects bool

func init() {
	Analyzer.Flags.BoolVar(&effects, "effects", false, "also fix literals and blocks whose elements call functions; check that their evaluation order does not matter")
}

func run(pass *analysis.Pass) (any, error) {
	unkeyed := unkeyedStructs(pass)
	names := structNames(pass)
	positional := siblingPositional(pass)
	for _, file := range pass.Files {
		if generated.File(file) {
			continue
		}
		exempt := exemptLines(pass, file)
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && !exempt(gen) {
				checkBlock(pass, gen)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if n != nil && exempt(n) {
				switch n.(type) {
				case *ast.StructType, *ast.InterfaceType, *ast.CompositeLit:
					return true
				}
			}
			switch n := n.(type) {
			case *ast.StructType:
				checkStruct(pass, n, unkeyed, positional[names[n]])
			case *ast.InterfaceType:
				checkInterface(pass, n)
			case *ast.CompositeLit:
				checkLiteral(pass, n)
			}
			return true
		})
	}
	return nil, nil
}

const exemption = "// ! unsorted"

func exemptLines(pass *analysis.Pass, file *ast.File) func(ast.Node) bool {
	lines := map[int]bool{}
	for _, group := range file.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, exemption) {
				lines[pass.Fset.Position(c.Slash).Line] = true
			}
		}
	}
	return func(n ast.Node) bool {
		line := pass.Fset.Position(n.Pos()).Line
		return lines[line] || lines[line-1]
	}
}

func multiline(pass *analysis.Pass, lit *ast.CompositeLit) bool {
	last := -1
	for _, elt := range lit.Elts {
		line := pass.Fset.Position(elt.Pos()).Line
		if line == last {
			return false
		}
		last = pass.Fset.Position(elt.End()).Line
	}
	return pass.Fset.Position(lit.Rbrace).Line > last
}

func lineEnd(pass *analysis.Pass, end token.Pos) token.Pos {
	tf := pass.Fset.File(end)
	src, err := pass.ReadFile(tf.Name())
	if err != nil {
		return end
	}
	i := tf.Offset(end)
	skip := func() {
		for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
			i++
		}
	}
	skip()
	if i < len(src) && src[i] == ',' {
		i++
		end = tf.Pos(i)
	}
	skip()
	if i+1 < len(src) && src[i] == '/' && src[i+1] == '/' {
		for i < len(src) && src[i] != '\n' {
			i++
		}
		end = tf.Pos(i)
	}
	return end
}

func structNames(pass *analysis.Pass) map[*ast.StructType]string {
	names := map[*ast.StructType]string{}
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok {
				if st, ok := spec.Type.(*ast.StructType); ok {
					names[st] = spec.Name.Name
				}
			}
			return true
		})
	}
	return names
}

func siblingPositional(pass *analysis.Pass) map[string]bool {
	positional := map[string]bool{}
	if len(pass.Files) == 0 {
		return positional
	}
	known := map[string]bool{}
	for _, file := range pass.Files {
		known[pass.Fset.File(file.Pos()).Name()] = true
	}
	paths, _ := filepath.Glob(filepath.Join(filepath.Dir(pass.Fset.File(pass.Files[0].Pos()).Name()), "*.go"))
	for _, path := range paths {
		if known[path] {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		var visit func(n ast.Node, element string)
		visit = func(n ast.Node, element string) {
			ast.Inspect(n, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				name := typeName(lit.Type)
				if lit.Type == nil {
					name = element
				}
				if len(lit.Elts) > 0 {
					if _, keyed := lit.Elts[0].(*ast.KeyValueExpr); !keyed && name != "" {
						positional[name] = true
					}
				}
				key, value := elementNames(lit.Type, element)
				for _, elt := range lit.Elts {
					if kv, ok := elt.(*ast.KeyValueExpr); ok {
						visit(kv.Key, key)
						elt = kv.Value
					}
					visit(elt, value)
				}
				return false
			})
		}
		visit(file, "")
	}
	return positional
}

func elementNames(expr ast.Expr, element string) (string, string) {
	switch t := expr.(type) {
	case nil:
		return element, element
	case *ast.ArrayType:
		return "", innerName(t.Elt)
	case *ast.MapType:
		return innerName(t.Key), innerName(t.Value)
	}
	return "", ""
}

func innerName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.ArrayType:
		return innerName(t.Elt)
	case *ast.MapType:
		return innerName(t.Value)
	}
	return typeName(expr)
}

func typeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.IndexExpr:
		return typeName(t.X)
	case *ast.IndexListExpr:
		return typeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.StarExpr:
		return typeName(t.X)
	}
	return ""
}

func unkeyedStructs(pass *analysis.Pass) []*types.Struct {
	var out []*types.Struct
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || len(lit.Elts) == 0 {
				return true
			}
			if _, keyed := lit.Elts[0].(*ast.KeyValueExpr); keyed {
				return true
			}
			if s, ok := underlyingStruct(pass.TypesInfo.TypeOf(lit)); ok {
				out = append(out, s)
			}
			return true
		})
	}
	return out
}

func underlyingStruct(t types.Type) (*types.Struct, bool) {
	if t == nil {
		return nil, false
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	return s, ok
}

func span(start, end token.Pos) func(src []byte, offset func(token.Pos) int) string {
	return func(src []byte, offset func(token.Pos) int) string {
		return string(src[offset(start):offset(end)])
	}
}

func source(pass *analysis.Pass, node ast.Node) string {
	tf := pass.Fset.File(node.Pos())
	src, err := pass.ReadFile(tf.Name())
	if err != nil {
		return ""
	}
	return string(src[tf.Offset(node.Pos()):tf.Offset(node.End())])
}

func fieldSpan(f *ast.Field) (token.Pos, token.Pos) {
	start, end := f.Pos(), f.End()
	if f.Doc != nil {
		start = f.Doc.Pos()
	}
	if f.Comment != nil {
		end = f.Comment.End()
	}
	return start, end
}

func checkStruct(pass *analysis.Pass, st *ast.StructType, unkeyed []*types.Struct, positionalElsewhere bool) {
	var items []item
	namesSorted := true
	for _, f := range st.Fields.List {
		start, end := fieldSpan(f)
		if len(f.Names) == 0 {
			items = append(items, item{end: end, key: strings.TrimPrefix(source(pass, f.Type), "*"), start: start, text: span(start, end)})
			continue
		}
		names := make([]string, len(f.Names))
		for i, name := range f.Names {
			names[i] = name.Name
		}
		text := span(start, end)
		if !slices.IsSorted(names) {
			namesSorted = false
			sortedNames := slices.Sorted(slices.Values(names))
			first, last := f.Names[0], f.Names[len(f.Names)-1]
			text = func(src []byte, offset func(token.Pos) int) string {
				return string(src[offset(start):offset(first.Pos())]) + strings.Join(sortedNames, ", ") + string(src[offset(last.End()):offset(end)])
			}
		}
		items = append(items, item{end: end, key: slices.Min(names), rank: 1, start: start, text: text})
	}
	t, _ := underlyingStruct(pass.TypesInfo.TypeOf(st))
	message := "struct fields must be sorted, embedded fields first"
	fixable := true
	switch {
	case positionalElsewhere || slices.ContainsFunc(unkeyed, func(s *types.Struct) bool { return t != nil && types.Identical(s, t) }):
		fixable, message = false, message+"; key its positional literals to enable the fix"
	case slices.ContainsFunc(st.Fields.List, func(f *ast.Field) bool { return f.Tag != nil }):
		fixable, message = false, message+"; it has field tags, so sort it by hand if encoders do not depend on field order"
	}
	report(pass, items, namesSorted, message, fixable)
}

func checkInterface(pass *analysis.Pass, it *ast.InterfaceType) {
	var items []item
	for _, f := range it.Methods.List {
		start, end := fieldSpan(f)
		if len(f.Names) == 0 {
			switch f.Type.(type) {
			case *ast.BinaryExpr, *ast.UnaryExpr:
				return
			}
			items = append(items, item{end: end, key: source(pass, f.Type), start: start, text: span(start, end)})
			continue
		}
		items = append(items, item{end: end, key: f.Names[0].Name, rank: 1, start: start, text: span(start, end)})
	}
	report(pass, items, true, "interface methods must be sorted, embedded interfaces first", true)
}

func checkLiteral(pass *analysis.Pass, lit *ast.CompositeLit) {
	t := pass.TypesInfo.TypeOf(lit)
	if t == nil || len(lit.Elts) < 2 {
		return
	}
	_, isMap := t.Underlying().(*types.Map)
	_, isStruct := underlyingStruct(t)
	if !isMap && !isStruct {
		return
	}
	var items []item
	var values []constant.Value
	lines := multiline(pass, lit)
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return
		}
		var key string
		if isStruct {
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				return
			}
			key = id.Name
		} else {
			value := pass.TypesInfo.Types[kv.Key].Value
			if value == nil || !ordered(value.Kind()) || (values != nil && value.Kind() != values[0].Kind()) {
				return
			}
			values = append(values, value)
			key = value.ExactString()
		}
		end := elt.End()
		if lines {
			end = lineEnd(pass, end)
		}
		items = append(items, item{end: end, key: key, start: elt.Pos(), text: span(elt.Pos(), end)})
	}
	if values != nil {
		order := make([]int, len(values))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int { return compareConstants(values[a], values[b]) })
		for rank, i := range order {
			items[i].rank, items[i].key = rank, ""
		}
	}
	report(pass, items, true, "keyed literal elements must be sorted by key", !hasEffects(lit))
}

func ordered(kind constant.Kind) bool {
	return kind == constant.Int || kind == constant.Float || kind == constant.String
}

func compareConstants(a, b constant.Value) int {
	switch {
	case constant.Compare(a, token.LSS, b):
		return -1
	case constant.Compare(a, token.GTR, b):
		return 1
	}
	return 0
}

func checkBlock(pass *analysis.Pass, gen *ast.GenDecl) {
	if !gen.Lparen.IsValid() || (gen.Tok != token.CONST && gen.Tok != token.VAR) || len(gen.Specs) < 2 {
		return
	}
	var items []item
	for _, spec := range gen.Specs {
		v := spec.(*ast.ValueSpec)
		if len(v.Values) == 0 && gen.Tok == token.CONST {
			return
		}
		iota := false
		ast.Inspect(v, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "iota" {
				iota = true
			}
			return !iota
		})
		if iota {
			return
		}
		start, end := v.Pos(), v.End()
		if v.Doc != nil {
			start = v.Doc.Pos()
		}
		if v.Comment != nil {
			end = v.Comment.End()
		}
		items = append(items, item{end: end, key: v.Names[0].Name, start: start, text: span(start, end)})
	}
	report(pass, items, true, gen.Tok.String()+" block must be sorted by name", !hasEffects(gen))
}

func hasEffects(node ast.Node) bool {
	if effects {
		return false
	}
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			found = true
		case *ast.UnaryExpr:
			found = found || n.Op == token.ARROW
		}
		return !found
	})
	return found
}

func report(pass *analysis.Pass, items []item, namesSorted bool, message string, fixable bool) {
	if len(items) == 0 {
		return
	}
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if items[a].rank != items[b].rank {
			return items[a].rank - items[b].rank
		}
		return strings.Compare(items[a].key, items[b].key)
	})
	first := -1
	for i, j := range order {
		if i != j {
			first = i
			break
		}
	}
	if first < 0 && namesSorted {
		return
	}
	if first < 0 {
		first = 0
	}
	diagnostic := analysis.Diagnostic{Message: message, Pos: items[first].start}
	if fixable {
		if edit, ok := reorder(pass, items, order); ok {
			diagnostic.SuggestedFixes = []analysis.SuggestedFix{{Message: "sort", TextEdits: []analysis.TextEdit{edit}}}
		}
	}
	pass.Report(diagnostic)
}

func reorder(pass *analysis.Pass, items []item, order []int) (analysis.TextEdit, bool) {
	tf := pass.Fset.File(items[0].start)
	src, err := pass.ReadFile(tf.Name())
	if err != nil {
		return analysis.TextEdit{}, false
	}
	var b strings.Builder
	for i, j := range order {
		b.WriteString(items[j].text(src, tf.Offset))
		if i < len(items)-1 {
			b.Write(src[tf.Offset(items[i].end):tf.Offset(items[i+1].start)])
		}
	}
	return analysis.TextEdit{End: items[len(items)-1].end, NewText: []byte(b.String()), Pos: items[0].start}, true
}
