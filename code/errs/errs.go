package errs

import (
	"go/ast"
	"go/types"
	"slices"
	"strconv"

	"github.com/DEADBA5E/tools/code/generated"
	"golang.org/x/tools/go/analysis"
)

const Path = "github.com/cockroachdb/errors"

var Analyzer = &analysis.Analyzer{
	Doc:  "require " + Path + " instead of errors, github.com/pkg/errors, golang.org/x/xerrors and fmt.Errorf",
	Name: "errs",
	Run:  run,
}

var replaceable = map[string]bool{"errors": true, "github.com/pkg/errors": true}

var rejected = map[string]bool{"errors": true, "github.com/pkg/errors": true, "golang.org/x/xerrors": true}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if generated.File(file) {
			continue
		}
		hasPath := slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool { return spec.Path.Value == strconv.Quote(Path) })
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil || !rejected[path] {
				continue
			}
			diagnostic := analysis.Diagnostic{End: spec.Path.End(), Message: "use " + Path + " instead of " + path, Pos: spec.Path.Pos()}
			if replaceable[path] && !hasPath {
				diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
					Message:   "import " + Path,
					TextEdits: []analysis.TextEdit{{End: spec.Path.End(), NewText: []byte(strconv.Quote(Path)), Pos: spec.Path.Pos()}},
				}}
			}
			pass.Report(diagnostic)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
			if ok && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" && fn.Name() == "Errorf" {
				pass.Reportf(sel.Pos(), "use errors.Newf or errors.Wrapf from %s instead of fmt.Errorf", Path)
			}
			return true
		})
	}
	return nil, nil
}
