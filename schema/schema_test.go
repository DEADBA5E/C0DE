package schema_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/DEADBA5E/C0DE/schema"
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
			pkg  string
			want []string
		}{
			{name: "exempt", pkg: "exempt"},
			{name: "valid", pkg: "valid"},
			{name: "violations", pkg: "schema", want: []string{
				"001_audits.sql:2:3: unexpected diagnostic: schema: table constraints must follow the columns",
				"001_audits.sql:4:3: unexpected diagnostic: schema: column logged: time columns must be DATETIME (uppercase: sqlc maps only that spelling to db.Time)",
				"schema.sql:10:3: unexpected diagnostic: schema: column updated_at: columns ending in _at must be DATETIME (uppercase: sqlc maps only that spelling to db.Time)",
				"schema.sql:16:3: unexpected diagnostic: schema: column id: columns must be sorted; move it before name",
				"schema.sql:20:31: unexpected diagnostic: schema: column archived_at: columns ending in _at must be DATETIME (uppercase: sqlc maps only that spelling to db.Time)",
				"schema.sql:4:3: unexpected diagnostic: schema: column deleted_at: columns ending in _at must be DATETIME (uppercase: sqlc maps only that spelling to db.Time)",
				"schema.sql:5:3: unexpected diagnostic: schema: column ends: time columns must end in _at",
				"schema.sql:8:3: unexpected diagnostic: schema: column Seen_AT: time columns must end in _at",
				"schema.sql:9:3: unexpected diagnostic: schema: column starts: time columns must be DATETIME (uppercase: sqlc maps only that spelling to db.Time)",
			}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				var c collector
				analysistest.Run(&c, analysistest.TestData(), schema.Analyzer, tc.pkg)
				var got []string
				for _, e := range c.errors {
					got = append(got, e[strings.LastIndex(e, "/")+1:])
				}
				slices.Sort(got)
				if !slices.Equal(got, tc.want) {
					t.Fatalf("diagnostics:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
				}
			})
		}
	})
}
