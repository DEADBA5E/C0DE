package sorted_test

import (
	"testing"

	"github.com/DEADBA5E/C0DE/sorted"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	t.Run("fixtures", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages")
		}
		for _, pkg := range []string{"sibling", "sorted"} {
			t.Run(pkg, func(t *testing.T) {
				analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), sorted.Analyzer, pkg)
			})
		}
	})
}
