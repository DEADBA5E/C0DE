package god

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
			{args: []string{"github.com/DEADBA5E/tools/code/spec"}, command: "vet", name: "module path package", want: []string{"vet", "github.com/DEADBA5E/tools/code/spec"}},
			{args: []string{"-vet", "off"}, command: "test", name: "vet value", want: []string{"test", "-vet", "off", "./...", "./code/..."}},
			{args: []string{"dead"}, command: "test", name: "module without dots", want: []string{"test", "dead"}},
			{args: []string{"-v"}, command: "vet", defaults: []string{"-vettool=/bin/god"}, name: "tool defaults first", want: []string{"vet", "-vettool=/bin/god", "-v", "./...", "./code/..."}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got := goArgs(tc.command, tc.defaults, tc.args, []string{"./...", "./code/..."})
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("arguments = %q; want %q", got, tc.want)
				}
			})
		}
	})
}

func TestContractCmd(t *testing.T) {
	t.Run("arguments", func(t *testing.T) {
		for name, args := range map[string][]string{"extra": {"check", "-v"}, "missing": nil, "unknown": {"bogus"}} {
			t.Run(name, func(t *testing.T) {
				if err := contractCmd(args); err == nil {
					t.Fatalf("contractCmd(%q) = nil; want usage error", args)
				}
			})
		}
	})
}

func TestIsVetTool(t *testing.T) {
	t.Run("arguments", func(t *testing.T) {
		tests := []struct {
			args []string
			name string
			want bool
		}{
			{args: []string{"-V=full"}, name: "version", want: true},
			{args: []string{"-flags"}, name: "flags", want: true},
			{args: []string{"-sorted", "/tmp/vet.cfg"}, name: "config", want: true},
			{name: "none"},
			{args: []string{"vet"}, name: "command"},
			{args: []string{"test", "-flags"}, name: "command with flag"},
			{args: []string{"review", "show", "x.cfg"}, name: "command ending in cfg"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := isVetTool(tc.args); got != tc.want {
					t.Fatalf("isVetTool(%q) = %v; want %v", tc.args, got, tc.want)
				}
			})
		}
	})
}

func TestFindTool(t *testing.T) {
	t.Run("workspaces", func(t *testing.T) {
		tests := []struct {
			modules map[string]string
			name    string
			want    godTool
		}{
			{modules: map[string]string{".": "module dead\n", "code": "module github.com/DEADBA5E/tools/code\n\ntool " + defaultTool + "\n"}, name: "god source", want: godTool{local: true, module: "code", pkg: defaultTool}},
			{modules: map[string]string{".": "module example.com/app\n\ntool " + defaultTool + "\n"}, name: "pinned god", want: godTool{pkg: defaultTool}},
			{modules: map[string]string{".": "module example.com/app\n\ntool example.com/app/cmd/god\n"}, name: "own god", want: godTool{local: true, module: ".", pkg: "example.com/app/cmd/god"}},
			{modules: map[string]string{".": "module example.com/app\n"}, name: "no tool", want: godTool{pkg: defaultTool}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Chdir(t.TempDir())
				var dirs []string
				for dir, gomod := range tc.modules {
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
						t.Fatal(err)
					}
					dirs = append(dirs, dir)
				}
				slices.Sort(dirs)
				got, err := findTool(dirs)
				if err != nil || got != tc.want {
					t.Fatalf("findTool = %+v, %v; want %+v", got, err, tc.want)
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
