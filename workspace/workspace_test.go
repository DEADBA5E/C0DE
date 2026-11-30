package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestModules(t *testing.T) {
	t.Run("layouts", func(t *testing.T) {
		tests := []struct {
			files   map[string]string
			name    string
			want    []string
			wantErr bool
		}{
			{files: map[string]string{"go.work": "go 1.27\n\nuse (\n\t.\n\t./code\n)\n"}, name: "workspace", want: []string{".", "code"}},
			{files: map[string]string{"go.mod": "module app\n\ngo 1.27\n"}, name: "module", want: []string{"."}},
			{files: map[string]string{"go.work": "go 1.27\n\nuse ../other\n"}, name: "outside", want: []string{"../other"}},
			{files: map[string]string{"go.work": "go 1.27\n"}, name: "empty", wantErr: true},
			{files: map[string]string{"README.md": ""}, name: "none", wantErr: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				root := t.TempDir()
				for name, content := range tc.files {
					if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				got, err := Modules(root)
				if (err != nil) != tc.wantErr || !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("Modules = %q, %v; want %q, error %v", got, err, tc.want, tc.wantErr)
				}
			})
		}
	})
}

func TestPatterns(t *testing.T) {
	t.Run("modules", func(t *testing.T) {
		tests := []struct {
			module string
			name   string
			want   string
		}{
			{module: ".", name: "root", want: "./..."},
			{module: "code", name: "directory", want: "./code/..."},
			{module: "app/api", name: "nested", want: "./app/api/..."},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := Patterns([]string{tc.module}); !reflect.DeepEqual(got, []string{tc.want}) {
					t.Fatalf("Patterns(%q) = %q; want %q", tc.module, got, tc.want)
				}
			})
		}
	})
}

func TestRoot(t *testing.T) {
	t.Run("layouts", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs go env")
		}
		tests := []struct {
			files   []string
			name    string
			wantErr bool
		}{
			{files: []string{"go.mod"}, name: "module"},
			{files: []string{"go.mod", "go.work"}, name: "workspace"},
			{name: "none", wantErr: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				root, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				for _, name := range tc.files {
					content := "module app\n\ngo 1.27\n"
					if name == "go.work" {
						content = "go 1.27\n\nuse .\n"
					}
					if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
					t.Fatal(err)
				}
				t.Chdir(filepath.Join(root, "sub"))
				t.Setenv("GOWORK", "")
				t.Setenv("GOFLAGS", "")
				got, err := Root()
				if tc.wantErr {
					if err == nil {
						t.Fatalf("Root = %q; want error", got)
					}
					return
				}
				if err != nil || got != root {
					t.Fatalf("Root = %q, %v; want %q", got, err, root)
				}
			})
		}
	})
}

func TestEnv(t *testing.T) {
	t.Run("layouts", func(t *testing.T) {
		tests := []struct {
			name string
			want string
			work bool
		}{
			{name: "module", want: "GOWORK=off"},
			{name: "workspace", want: "GOWORK=", work: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				root := t.TempDir()
				want := tc.want
				if tc.work {
					if err := os.WriteFile(filepath.Join(root, "go.work"), nil, 0o644); err != nil {
						t.Fatal(err)
					}
					want += filepath.Join(root, "go.work")
				}
				if got := Env(root); got != want {
					t.Fatalf("Env = %q; want %q", got, want)
				}
			})
		}
	})
}
