package god

import (
	"os"
	"strings"
	"testing"
)

func TestDev(t *testing.T) {
	t.Run("air flags", func(t *testing.T) {
		tests := []struct {
			args    []string
			exclude string
			include string
			name    string
			want    map[string]string
		}{
			{name: "defaults", want: map[string]string{
				"-build.cmd":         "go build -o bin/dev/app ./cmd/server",
				"-build.exclude_dir": "bin,testdata",
				"-build.full_bin":    "exec bin/dev/app",
				"-build.include_ext": "go,gox,sql,yaml",
				"-build.pre_cmd":     "'/usr/local/bin/god' generate",
			}},
			{args: []string{"-addr", ":9000", "-db", "my tasks.db"}, name: "program flags", want: map[string]string{
				"-build.full_bin": "exec bin/dev/app '-addr' ':9000' '-db' 'my tasks.db'",
			}},
			{exclude: "tools", name: "nested god source", want: map[string]string{
				"-build.exclude_dir": "bin,testdata,tools",
				"-build.include_dir": "",
			}},
			{include: "app", name: "nested app beside root god", want: map[string]string{
				"-build.exclude_dir": "bin,testdata",
				"-build.include_dir": "app",
			}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				args := devArgs("/usr/local/bin/god", "./cmd/server", tc.exclude, tc.include, tc.args)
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
	t.Run("command", func(t *testing.T) {
		tests := []struct {
			dirs       []string
			modules    []string
			name       string
			want       string
			wantErr    bool
			wantModule string
		}{
			{dirs: []string{"cmd/contract", "cmd/server"}, name: "server", want: "./cmd/server"},
			{dirs: []string{"cmd/app"}, name: "only command", want: "./cmd/app"},
			{dirs: []string{"cmd/app", "cmd/god"}, name: "beside own god", want: "./cmd/app"},
			{dirs: []string{"cmd/a", "cmd/b"}, name: "ambiguous", wantErr: true},
			{dirs: []string{"cmd/god", "app/cmd/contract", "app/cmd/server"}, modules: []string{".", "app"}, name: "nested module server", want: "./app/cmd/server", wantModule: "app"},
			{dirs: []string{"cmd/tool", "app/cmd/server"}, modules: []string{".", "app"}, name: "server wins across modules", want: "./app/cmd/server", wantModule: "app"},
			{dirs: []string{"cmd/server", "app/cmd/server"}, modules: []string{".", "app"}, name: "two servers", wantErr: true},
			{name: "none", wantErr: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Chdir(t.TempDir())
				for _, dir := range tc.dirs {
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				modules := tc.modules
				if modules == nil {
					modules = []string{"."}
				}
				wantModule := tc.wantModule
				if wantModule == "" && !tc.wantErr {
					wantModule = "."
				}
				module, got, err := devCommand(modules)
				if (err != nil) != tc.wantErr || got != tc.want || module != wantModule {
					t.Fatalf("devCommand = %q, %q, %v; want %q, %q, error %v", module, got, err, wantModule, tc.want, tc.wantErr)
				}
			})
		}
	})
}
