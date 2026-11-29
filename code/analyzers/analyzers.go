package analyzers

import (
	"dead/code/comment"
	"dead/code/errs"
	"dead/code/sorted"
	"dead/code/spec"
	"golang.org/x/tools/go/analysis"
)

var All = []*analysis.Analyzer{comment.Analyzer, errs.Analyzer, sorted.Analyzer, spec.Analyzer}
