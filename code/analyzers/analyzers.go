package analyzers

import (
	"github.com/DEADBA5E/tools/code/apitypes"
	"github.com/DEADBA5E/tools/code/comment"
	"github.com/DEADBA5E/tools/code/errs"
	"github.com/DEADBA5E/tools/code/schema"
	"github.com/DEADBA5E/tools/code/sorted"
	"github.com/DEADBA5E/tools/code/spec"
	"golang.org/x/tools/go/analysis"
)

var All = []*analysis.Analyzer{apitypes.Analyzer, comment.Analyzer, errs.Analyzer, schema.Analyzer, sorted.Analyzer, spec.Analyzer}
