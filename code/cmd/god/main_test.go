package main

import (
	"reflect"
	"testing"
)

func TestGoArgs(t *testing.T) {
	t.Run("forwarding", func(t *testing.T) {
		tests := []struct {
			name     string
			command  string
			defaults []string
			args     []string
			want     []string
		}{
			{name: "defaults", command: "test", want: []string{"test", "./code/..."}},
			{name: "verbose", command: "test", args: []string{"-v"}, want: []string{"test", "-v", "./code/..."}},
			{name: "flag values", command: "test", args: []string{"-v", "-run", "TestSpec/shape", "-count=1"}, want: []string{"test", "-v", "-run", "TestSpec/shape", "-count=1", "./code/..."}},
			{name: "explicit packages", command: "test", args: []string{"-v", "./code/spec"}, want: []string{"test", "-v", "./code/spec"}},
			{name: "module path package", command: "vet", args: []string{"dead/code/spec"}, want: []string{"vet", "dead/code/spec"}},
			{name: "tool defaults first", command: "vet", defaults: []string{"-vettool=/bin/deadcode"}, args: []string{"-v"}, want: []string{"vet", "-vettool=/bin/deadcode", "-v", "./code/..."}},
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
			name      string
			args      []string
			want      [][]string
			wantError bool
		}{
			{name: "generate", args: []string{"generate"}, want: [][]string{{"go", "build", "-o", toolPath("contract"), "./code/cmd/contract"}, {toolPath("contract")}}},
			{name: "check with flags", args: []string{"check", "-v"}, want: [][]string{{"go", "build", "-o", toolPath("contract"), "-v", "./code/cmd/contract"}, {toolPath("contract"), "-diff"}}},
			{name: "missing", wantError: true},
			{name: "unknown", args: []string{"bogus"}, wantError: true},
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
