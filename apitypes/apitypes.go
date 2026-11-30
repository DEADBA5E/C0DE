package apitypes

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const (
	Huma = "github.com/danielgtaylor/huma/v2"
	In   = "In"
	Out  = "Out"
)

var Analyzer = &analysis.Analyzer{
	Doc:  "require Huma request bodies to be named types ending in " + In + ", and response bodies named types ending in " + Out + " or no suffix",
	Name: "apitypes",
	Run:  run,
}

var (
	operations       = map[string]bool{"Delete": true, "Get": true, "Patch": true, "Post": true, "Put": true, "Register": true}
	rejectedSuffixes = []string{"Body", "Input", "Output", "Request", "Response"}
)

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if args, ok := operation(pass, call); ok {
				checkBody(pass, call, args.At(0), true)
				checkBody(pass, call, args.At(1), false)
			}
			return true
		})
	}
	return nil, nil
}

func operation(pass *analysis.Pass, call *ast.CallExpr) (*types.TypeList, bool) {
	fun := ast.Unparen(call.Fun)
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	var ident *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		ident = f
	case *ast.SelectorExpr:
		ident = f.Sel
	default:
		return nil, false
	}
	fn, ok := pass.TypesInfo.Uses[ident].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != Huma || !operations[fn.Name()] {
		return nil, false
	}
	instance, ok := pass.TypesInfo.Instances[ident]
	if !ok || instance.TypeArgs.Len() != 2 {
		return nil, false
	}
	return instance.TypeArgs, true
}

func checkBody(pass *analysis.Pass, call *ast.CallExpr, wrapper types.Type, input bool) {
	st, ok := deref(wrapper).Underlying().(*types.Struct)
	if !ok {
		return
	}
	for field := range st.Fields() {
		if field.Name() != "Body" {
			continue
		}
		body := element(deref(field.Type()))
		named, ok := types.Unalias(body).(*types.Named)
		if !ok {
			if _, anonymous := body.Underlying().(*types.Struct); anonymous {
				pass.Reportf(call.Pos(), "apitypes: %s body must be a named type, which names its schema", kind(input))
			}
			return
		}
		if _, isStruct := named.Underlying().(*types.Struct); isStruct {
			if problem := check(named.Obj().Name(), input); problem != "" {
				pass.Reportf(call.Pos(), "apitypes: %s body %s %s", kind(input), named.Obj().Name(), problem)
			}
		}
		return
	}
}

func check(name string, input bool) string {
	for _, suffix := range rejectedSuffixes {
		if strings.HasSuffix(name, suffix) {
			return "must not end in " + suffix + "; use Foo" + In + " for requests and Foo or Foo" + Out + " for responses"
		}
	}
	switch {
	case input && !strings.HasSuffix(name, In):
		return "must end in " + In
	case !input && strings.HasSuffix(name, In):
		return "must not end in " + In + "; use Foo or Foo" + Out
	}
	return ""
}

func kind(input bool) string {
	if input {
		return "request"
	}
	return "response"
}

func deref(t types.Type) types.Type {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

func element(t types.Type) types.Type {
	switch u := types.Unalias(t).(type) {
	case *types.Slice:
		return deref(u.Elem())
	case *types.Array:
		return deref(u.Elem())
	}
	return t
}
