package main

import (
	"strings"
	"testing"
)

func TestDev(t *testing.T) {
	t.Run("air flags", func(t *testing.T) {
		tests := []struct {
			name string
			opts devOptions
			want map[string]string
		}{
			{name: "defaults", opts: devOptions{api: "localhost:8080", db: "tasks.db", ui: "localhost:8090"}, want: map[string]string{
				"-build.exclude_dir": "bin,code,testdata",
				"-build.full_bin":    "bin/dev/api -addr 'localhost:8080' -db 'tasks.db' & api=$!; bin/dev/ui -addr 'localhost:8090' -db 'tasks.db' & ui=$!; trap 'kill -TERM $api $ui' INT TERM; wait; wait",
				"-build.include_ext": "go,gox,sql,yaml",
				"-build.pre_cmd":     "'/usr/local/bin/god' generate",
			}},
			{name: "quoted paths", opts: devOptions{api: ":9000", db: "my tasks.db", ui: ":9001"}, want: map[string]string{
				"-build.full_bin": "bin/dev/api -addr ':9000' -db 'my tasks.db' & api=$!; bin/dev/ui -addr ':9001' -db 'my tasks.db' & ui=$!; trap 'kill -TERM $api $ui' INT TERM; wait; wait",
			}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				args := devArgs("/usr/local/bin/god", tc.opts)
				got := map[string]string{}
				for i := 0; i+1 < len(args); i += 2 {
					got[args[i]] = args[i+1]
				}
				for flag, want := range tc.want {
					if got[flag] != want {
						t.Errorf("%s = %q; want %q", flag, got[flag], want)
					}
				}
				if len(args)%2 != 0 || !strings.HasPrefix(args[0], "-") {
					t.Fatalf("args = %q; want flag and value pairs", args)
				}
			})
		}
	})
}
