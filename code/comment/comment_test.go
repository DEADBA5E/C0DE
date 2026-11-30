package comment_test

import (
	"testing"

	"github.com/DEADBA5E/tools/code/comment"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	t.Run("fixtures", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages")
		}
		for _, pkg := range []string{"comments", "generated"} {
			t.Run(pkg, func(t *testing.T) {
				analysistest.Run(t, analysistest.TestData(), comment.Analyzer, pkg)
			})
		}
	})
}
