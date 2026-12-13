package comment_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/DEADBA5E/C0DE/comment"
	"golang.org/x/tools/go/analysis/analysistest"
)

type collector struct {
	errors []string
}

func (c *collector) Errorf(format string, args ...any) {
	c.errors = append(c.errors, fmt.Sprintf(format, args...))
}

func TestAnalyzer(t *testing.T) {
	t.Run("fixtures", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages")
		}
		tests := []struct {
			name string
			want []string
		}{
			{name: "comments"},
			{name: "generated"},
			{name: "separator", want: []string{`separator.go:3:1: unexpected diagnostic: comments must start with "// !"`}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				var c collector
				analysistest.Run(&c, analysistest.TestData(), comment.Analyzer, tc.name)
				var got []string
				for _, e := range c.errors {
					file := strings.TrimPrefix(e, tc.name+"/")
					got = append(got, file)
				}
				if !slices.Equal(got, tc.want) {
					t.Fatalf("diagnostics:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
				}
			})
		}
	})
}
