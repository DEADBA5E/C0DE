package errs_test

import (
	"testing"

	"github.com/DEADBA5E/tools/code/errs"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	t.Run("fixtures", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages")
		}
		for _, pkg := range []string{"bad", "both", "good", "generated"} {
			t.Run(pkg, func(t *testing.T) {
				analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), errs.Analyzer, pkg)
			})
		}
	})
}
