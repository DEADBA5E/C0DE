package analyzers

import (
	"github.com/DEADBA5E/C0DE/apitypes"
	"github.com/DEADBA5E/C0DE/comment"
	"github.com/DEADBA5E/C0DE/errs"
	"github.com/DEADBA5E/C0DE/schema"
	"github.com/DEADBA5E/C0DE/sorted"
	"github.com/DEADBA5E/C0DE/spec"
	"golang.org/x/tools/go/analysis"
)

var All = []*analysis.Analyzer{apitypes.Analyzer, comment.Analyzer, errs.Analyzer, schema.Analyzer, sorted.Analyzer, spec.Analyzer}
