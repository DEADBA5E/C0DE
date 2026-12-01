package god

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	t.Run("parse", func(t *testing.T) {
		tests := []struct {
			err  string
			in   string
			name string
			want func(*config)
		}{
			{name: "defaults", want: func(*config) {}},
			{in: "{\n  // ! keep bots out\n  \"commits\": {\"skipAuthors\": [],},\n}\n", name: "jsonc", want: func(c *config) { c.Commits.SkipAuthors = []string{} }},
			{in: `{"test": {"budget": "1s"}}`, name: "partial keeps other defaults", want: func(c *config) { c.Test.Budget = duration(time.Second) }},
			{in: `{"contracts": {"enabled": false}}`, name: "contracts off", want: func(c *config) { c.Contracts.Enabled = false }},
			{err: `unknown field "commit"`, in: `{"commit": {}}`, name: "unknown field"},
			{err: "want a string", in: `{"test": {"budget": 100}}`, name: "numeric duration"},
			{err: "invalid duration", in: `{"test": {"budget": "soon"}}`, name: "bad duration"},
			{err: "commits.style", in: `{"commits": {"style": "h1, bogus"}}`, name: "bad style"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := parseConfig([]byte(tc.in))
				if tc.err != "" {
					if err == nil || !strings.Contains(err.Error(), tc.err) {
						t.Fatalf("parseConfig(%q) = %v; want %q", tc.in, err, tc.err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				want, _ := parseConfig(nil)
				tc.want(&want)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("parseConfig(%q) = %+v; want %+v", tc.in, got, want)
				}
			})
		}
	})
	t.Run("missing file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		cfg, err := loadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.Commits.Areas || cfg.Commits.Width != 72 || !cfg.Contracts.Enabled || time.Duration(cfg.Test.Budget) != time.Second || time.Duration(cfg.Test.PackageBudget) != 10*time.Second {
			t.Fatalf("loadConfig() without %s = %+v; want the defaults", configFile, cfg)
		}
	})
}
