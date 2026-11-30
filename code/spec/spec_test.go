package spec_test

import (
	"github.com/DEADBA5E/tools/code/spec"
	"golang.org/x/tools/go/analysis/analysistest"
	"testing"
)

func TestSpec(t *testing.T) {
	t.Run("hierarchy", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages")
		}
		tests := []struct{ name, pattern string }{{"shapes", "shape"}}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				analysistest.Run(t, analysistest.TestData(), spec.Analyzer, tc.pattern)
			})
		}
	})
}
