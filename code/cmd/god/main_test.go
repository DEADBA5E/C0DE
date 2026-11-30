package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestGoArgs(t *testing.T) {
	t.Run("forwarding", func(t *testing.T) {
		tests := []struct {
			args     []string
			command  string
			defaults []string
			name     string
			want     []string
		}{
			{command: "test", name: "defaults", want: []string{"test", "./...", "./code/..."}},
			{args: []string{"-v"}, command: "test", name: "verbose", want: []string{"test", "-v", "./...", "./code/..."}},
			{args: []string{"-v", "-run", "TestSpec/shape", "-count=1"}, command: "test", name: "flag values", want: []string{"test", "-v", "-run", "TestSpec/shape", "-count=1", "./...", "./code/..."}},
			{args: []string{"-v", "./code/spec"}, command: "test", name: "explicit packages", want: []string{"test", "-v", "./code/spec"}},
			{args: []string{"-sorted.effects", "./code/spec"}, command: "fix", name: "analyzer bool flag", want: []string{"fix", "-sorted.effects", "./code/spec"}},
			{args: []string{"-coverprofile", "./c.out"}, command: "test", name: "flag value path", want: []string{"test", "-coverprofile", "./c.out", "./...", "./code/..."}},
			{args: []string{"-o", "./x", "-v", "./code/spec"}, command: "test", name: "flag value path then package", want: []string{"test", "-o", "./x", "-v", "./code/spec"}},
			{args: []string{"-coverprofile=./c.out"}, command: "test", name: "equals flag value", want: []string{"test", "-coverprofile=./c.out", "./...", "./code/..."}},
			{args: []string{"dead/code/spec"}, command: "vet", name: "module path package", want: []string{"vet", "dead/code/spec"}},
			{args: []string{"-v"}, command: "vet", defaults: []string{"-vettool=/bin/deadcode"}, name: "tool defaults first", want: []string{"vet", "-vettool=/bin/deadcode", "-v", "./...", "./code/..."}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got := goArgs(tc.command, tc.defaults, tc.args, defaultPackages)
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("arguments = %q; want %q", got, tc.want)
				}
			})
		}
	})
}

func TestContractCmd(t *testing.T) {
	t.Run("arguments", func(t *testing.T) {
		tests := []struct {
			args      []string
			name      string
			want      [][]string
			wantError bool
		}{
			{args: []string{"generate"}, name: "generate", want: [][]string{{"go", "build", "-o", toolPath("contract"), "./code/cmd/contract"}, {toolPath("contract")}}},
			{args: []string{"check", "-v"}, name: "check with flags", want: [][]string{{"go", "build", "-o", toolPath("contract"), "-v", "./code/cmd/contract"}, {toolPath("contract"), "-diff"}}},
			{name: "missing", wantError: true},
			{args: []string{"bogus"}, name: "unknown", wantError: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Chdir(t.TempDir())
				var got [][]string
				saved := execCmd
				t.Cleanup(func() { execCmd = saved })
				execCmd = func(name string, args ...string) error {
					got = append(got, append([]string{name}, args...))
					return nil
				}
				err := contractCmd(tc.args)
				if (err != nil) != tc.wantError {
					t.Fatalf("error = %v; want error %v", err, tc.wantError)
				}
				if !tc.wantError && !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("commands = %q; want %q", got, tc.want)
				}
			})
		}
	})
}

func TestSourceFiles(t *testing.T) {
	t.Run("kinds", func(t *testing.T) {
		tests := []struct {
			list func() ([]string, error)
			name string
			want []string
		}{
			{list: goFiles, name: "go skips gox output", want: []string{"main.go", "ui/ui.go"}},
			{list: goxFiles, name: "gox templates", want: []string{"ui/page.gox"}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Chdir(t.TempDir())
				for _, name := range []string{"main.go", "ui/ui.go", "ui/page.gox", "ui/page.x.go", "ui/testdata/fixture.go", ".git/hook.go"} {
					if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(name, nil, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				got, err := tc.list()
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("files = %q; want %q", got, tc.want)
				}
			})
		}
	})
}
