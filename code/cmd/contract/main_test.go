package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, files map[string]string) string {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const printer = `package main

import "os"

func main() { os.Stdout.WriteString(%q) }
`

func TestModuleContracts(t *testing.T) {
	t.Run("workspace", func(t *testing.T) {
		tests := []struct {
			name string
			want []string
			work string
		}{
			{name: "skips code", want: []string{".", "app"}, work: "go 1.27\n\nuse (\n\t.\n\t./code\n\t./app\n)\n"},
			{name: "single", work: "go 1.27\n\nuse ./code\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := workspaceModules(writeFiles(t, map[string]string{"go.work": tc.work}))
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("modules = %q; want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("run", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs go run")
		}
		tests := []struct {
			name    string
			output  string
			want    map[string]string
			wantErr string
		}{
			{name: "files", output: "-- api.yaml --\nopenapi: 3.1.0\n-- db.sql --\nCREATE TABLE t (id INTEGER);\n", want: map[string]string{"api.yaml": "openapi: 3.1.0\n", "db.sql": "CREATE TABLE t (id INTEGER);\n", "tests.txt": "tests\n"}},
			{name: "duplicate", output: "-- tests.txt --\nagain\n", wantErr: "contract tests.txt is generated twice"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				root := writeFiles(t, map[string]string{
					"app/cmd/contract/main.go": fmt.Sprintf(printer, tc.output),
					"app/go.mod":               "module app\n\ngo 1.27\n",
					"empty/go.mod":             "module empty\n\ngo 1.27\n",
					"go.work":                  "go 1.27\n\nuse (\n\t./app\n\t./empty\n)\n",
				})
				contracts := map[string][]byte{"tests.txt": []byte("tests\n")}
				for _, module := range []string{"app", "empty"} {
					if err := moduleContracts(root, module, contracts); err != nil {
						if tc.wantErr == "" || !strings.Contains(err.Error(), tc.wantErr) {
							t.Fatalf("moduleContracts(%s) = %v; want %q", module, err, tc.wantErr)
						}
						return
					}
				}
				got := map[string]string{}
				for name, data := range contracts {
					got[name] = string(data)
				}
				if tc.wantErr != "" || !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("contracts = %q, err nil; want %q, %q", got, tc.want, tc.wantErr)
				}
			})
		}
	})
}

func TestOrphaned(t *testing.T) {
	t.Run("files", func(t *testing.T) {
		tests := []struct {
			files map[string]string
			name  string
			want  []string
		}{
			{files: map[string]string{"contract/db.sql": "", "contract/tests.txt": ""}, name: "none"},
			{files: map[string]string{"contract/.db.sql-1": "", "contract/old.yaml": "", "contract/tests.txt": ""}, name: "stale", want: []string{"old.yaml"}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				dir := filepath.Join(writeFiles(t, tc.files), "contract")
				got, err := orphaned(dir, map[string][]byte{"db.sql": nil, "tests.txt": nil})
				if err != nil {
					t.Fatal(err)
				}
				var names []string
				for _, path := range got {
					names = append(names, filepath.Base(path))
				}
				if !reflect.DeepEqual(names, tc.want) {
					t.Fatalf("orphaned = %q; want %q", names, tc.want)
				}
			})
		}
	})
}
