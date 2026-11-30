package analyzers

import (
	"dead/code/apitypes"
	"dead/code/comment"
	"dead/code/errs"
	"dead/code/schema"
	"dead/code/sorted"
	"dead/code/spec"
	"golang.org/x/tools/go/analysis"
)

var All = []*analysis.Analyzer{apitypes.Analyzer, comment.Analyzer, errs.Analyzer, schema.Analyzer, sorted.Analyzer, spec.Analyzer}
