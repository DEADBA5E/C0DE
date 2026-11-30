package spec_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/DEADBA5E/C0DE/spec"
)

const contractSource = `package sample
import "testing"
func TestExample(t *testing.T) {
 t.Run("group", func(t *testing.T) {
  tests := []struct{name string; input int}{{"beta", 2}, {"alpha", 1}}
  for _, tc := range tests {
   t.Run(tc.name, func(t *testing.T) { t.Log(tc.input) })
  }
 })
}
`

func writeFixture(t *testing.T, dir, source string) {
	t.Helper()
	files := map[string]string{
		"go.work":               "go 1.27.3\nuse ./sample\n",
		"sample/go.mod":         "module example.com/sample\ngo 1.27.3\n",
		"sample/sample_test.go": source,
	}
	for path, content := range files {
		filename := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestContract(t *testing.T) {
	t.Run("extraction", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages")
		}
		tests := []struct {
			changed     bool
			contract    string
			name        string
			old         string
			replacement string
			wantError   string
		}{
			{name: "unchanged"},
			{name: "row order", old: `{"beta", 2}, {"alpha", 1}`, replacement: `{"alpha", 1}, {"beta", 2}`},
			{name: "formatting", old: `func TestExample`, replacement: "\n// documentation\nfunc TestExample"},
			{name: "body", old: `t.Log(tc.input)`, replacement: `t.Log("different body")`},
			{changed: true, name: "rename", old: `"alpha"`, replacement: `"gamma"`},
			{changed: true, name: "addition", old: `{"alpha", 1}`, replacement: `{"alpha", 1}, {"gamma", 3}`},
			{changed: true, name: "removal", old: `{"beta", 2}, `, replacement: ``},
			{name: "keyed struct", old: `{"beta", 2}, {"alpha", 1}`, replacement: `{input: 2, name: "beta"}, {name: "alpha", input: 1}`},
			{name: "array", old: `[]struct`, replacement: `[...]struct`},
			{name: "sparse array", old: `[]struct`, replacement: `[3]struct`, wantError: "sparse array"},
			{name: "indexed slice", old: `{{"beta", 2}, {"alpha", 1}}`, replacement: `{0: {"beta", 2}, 2: {"alpha", 1}}`, wantError: "indexed table"},
			{name: "map", old: `tests := []struct{name string; input int}{{"beta", 2}, {"alpha", 1}}
  for _, tc := range tests {
   t.Run(tc.name, func(t *testing.T) { t.Log(tc.input) })`, replacement: `for name := range map[string]int{"alpha": 1, "beta": 2} {
   t.Run(name, func(t *testing.T) {})`},
			{name: "strings", old: `tests := []struct{name string; input int}{{"beta", 2}, {"alpha", 1}}
  for _, tc := range tests {
   t.Run(tc.name, func(t *testing.T) { t.Log(tc.input) })`, replacement: `for _, name := range []string{"alpha", "beta"} {
   t.Run(name, func(t *testing.T) {})`},
			{changed: true, name: "external tests", old: `package sample`, replacement: `package sample_test`},
			{name: "duplicate", old: `"alpha"`, replacement: `"beta"`, wantError: "duplicate or runtime-colliding"},
			{name: "runtime collision", old: `{"beta", 2}, {"alpha", 1}`, replacement: `{"a b", 2}, {"a_b", 1}`, wantError: "duplicate or runtime-colliding"},
			{name: "slash", old: `"alpha"`, replacement: `"a/b"`, wantError: "contain no slash"},
			{name: "newline", old: `"alpha"`, replacement: `"a\nb"`, wantError: "control characters"},
			{name: "padded", old: `"alpha"`, replacement: `" alpha"`, wantError: "leading or trailing space"},
			{changed: true, name: "slow group", old: ` t.Run("group", func(t *testing.T) {`, replacement: ` t.Run("group", func(t *testing.T) { if testing.Short() { t.Skip("slow") }`},
			{changed: true, name: "slow test", old: `func TestExample(t *testing.T) {`, replacement: `func TestExample(t *testing.T) { if testing.Short() { t.Skip("slow") }`},
			{name: "slow marker name", old: `"alpha"`, replacement: `"alpha [slow]"`, wantError: "must not end in"},
			{name: "dynamic", old: `"alpha"`, replacement: `stringsName()`, wantError: "constant string"},
			{name: "mutation", old: `for _, tc := range tests`, replacement: `tests[0].name = "changed"; for _, tc := range tests`, wantError: "no mutations or aliases"},
			{name: "conditional", old: `t.Run(tc.name, func(t *testing.T) { t.Log(tc.input) })`, replacement: `if tc.input > 0 { t.Run(tc.name, func(t *testing.T) {}) }`, wantError: "cases must run unconditionally"},
			{changed: true, contract: "TestExample\n    group\n", name: "single case group", old: `tests := []struct{name string; input int}{{"beta", 2}, {"alpha", 1}}
  for _, tc := range tests {
   t.Run(tc.name, func(t *testing.T) { t.Log(tc.input) })
  }`, replacement: `t.Log("one case")`},
			{name: "computed table", old: `[]struct{name string; input int}{{"beta", 2}, {"alpha", 1}}`, replacement: `make([]struct{name string; input int}, 1)`, wantError: "computed tables"},
		}
		dir := t.TempDir()
		writeFixture(t, dir, contractSource)
		generated, err := spec.GenerateContracts(dir)
		if err != nil {
			t.Fatal(err)
		}
		before := generated["sample"]
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				source := contractSource
				if tc.old != "" {
					source = strings.Replace(source, tc.old, tc.replacement, 1)
				}
				source += "\nfunc stringsName() string { return \"dynamic\" }\n"
				writeFixture(t, dir, source)
				generated, err := spec.GenerateContracts(dir)
				after := generated["sample"]
				if tc.wantError != "" {
					if err == nil || !strings.Contains(err.Error(), tc.wantError) {
						t.Fatalf("error = %v; want %q", err, tc.wantError)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if tc.contract != "" && !strings.HasSuffix(string(after), tc.contract) {
					t.Fatalf("contract = %q; want it to end with %q", after, tc.contract)
				}
				if changed := !bytes.Equal(before, after); changed != tc.changed {
					t.Fatalf("changed = %v; want %v\nbefore: %s\nafter: %s", changed, tc.changed, before, after)
				}
			})
		}
	})
	t.Run("modules", func(t *testing.T) {
		if testing.Short() {
			t.Skip("loads packages")
		}
		dir := t.TempDir()
		test := "package %s\n\nimport \"testing\"\n\nfunc Test%s(t *testing.T) {\n\tt.Run(\"group\", func(t *testing.T) {})\n}\n"
		for path, content := range map[string]string{
			"a/a_test.go":  fmt.Sprintf(test, "a", "A"),
			"a/go.mod":     "module example.com/a\ngo 1.27.3\n",
			"b/b_test.go":  fmt.Sprintf(test, "b", "B"),
			"b/go.mod":     "module example.com/b\ngo 1.27.3\n",
			"empty/go.mod": "module example.com/empty\ngo 1.27.3\n",
			"empty/x.go":   "package empty\n",
			"go.work":      "go 1.27.3\nuse (\n\t./a\n\t./b\n\t./empty\n)\n",
		} {
			filename := filepath.Join(dir, path)
			if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		generated, err := spec.GenerateContracts(dir)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for module, contract := range generated {
			got[module] = strings.TrimPrefix(string(contract), spec.Header)
		}
		want := map[string]string{"a": "example.com/a\n  TestA\n    group\n", "b": "example.com/b\n  TestB\n    group\n", "empty": ""}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("contracts = %q; want %q", got, want)
		}
	})
	t.Run("format", func(t *testing.T) {
		tests := []struct {
			name     string
			packages []spec.PackageSpec
			want     string
		}{
			{name: "empty"},
			{name: "cases", packages: []spec.PackageSpec{{Path: "example.com/a", Tests: []spec.TestSpec{{Groups: []spec.GroupSpec{{Cases: []string{"one", "two words"}, Name: "group"}}, Name: "TestA"}}}}, want: "example.com/a\n  TestA\n    group\n      one\n      two words\n"},
			{name: "test without groups", packages: []spec.PackageSpec{{Path: "example.com/a", Tests: []spec.TestSpec{{Name: "TestA"}, {Name: "TestB"}}}}, want: "example.com/a\n  TestA\n  TestB\n"},
			{name: "slow", packages: []spec.PackageSpec{{Path: "example.com/a", Tests: []spec.TestSpec{{Groups: []spec.GroupSpec{{Cases: []string{"one"}, Name: "group", Slow: true}}, Name: "TestA", Slow: true}}}}, want: "example.com/a\n  TestA [slow]\n    group [slow]\n      one\n"},
			{name: "group without cases", packages: []spec.PackageSpec{{Path: "example.com/a", Tests: []spec.TestSpec{{Groups: []spec.GroupSpec{{Name: "group"}}, Name: "TestA"}}}}, want: "example.com/a\n  TestA\n    group\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := string(spec.FormatContract(tc.packages)); got != spec.Header+tc.want {
					t.Fatalf("contract =\n%s\nwant\n%s%s", got, spec.Header, tc.want)
				}
			})
		}
	})
}

func TestDiffContract(t *testing.T) {
	t.Run("comparison", func(t *testing.T) {
		tests := []struct {
			current, generated, name, want string
			missing                        bool
		}{
			{current: "same\n", generated: "same\n", name: "current"},
			{current: "old\n", generated: "new\n", name: "stale", want: "@@ -1 +1 @@\n-old\n+new\n"},
			{generated: "new\n", missing: true, name: "missing", want: "@@ -0,0 +1 @@\n+new\n"},
			{current: "1\n2\n3\n4\n5\n6\n7\n8\n9\n", generated: "1\n2\n3\n4\nfive\n6\n7\n8\n9\n", name: "context", want: "@@ -2,7 +2,7 @@\n 2\n 3\n 4\n-5\n+five\n 6\n 7\n 8\n"},
			{current: "a\n1\n2\n3\n4\n5\n6\n7\nb\n", generated: "A\n1\n2\n3\n4\n5\n6\n7\nB\n", name: "separate hunks", want: "@@ -1,4 +1,4 @@\n-a\n+A\n 1\n 2\n 3\n@@ -6,4 +6,4 @@\n 5\n 6\n 7\n-b\n+B\n"},
			{current: "old", generated: "new\n", name: "no trailing newline", want: "@@ -1 +1 @@\n-old\n\\ No newline at end of file\n+new\n"},
			{current: "p\n  TestA\n    g\n      a\n      b\n      c\n      d\n      e\n", generated: "p\n  TestA\n    g\n      a\n      b\n      c\n      d\n      e\n      f\n", name: "added case section", want: "@@ -6,3 +6,4 @@ p TestA/g\n       c\n       d\n       e\n+      f\n"},
			{current: "p\n  TestA [slow]\n    g [slow]\n      a\n", generated: "p\n  TestA [slow]\n    g [slow]\n      a\n      b\n", name: "slow parent section", want: "@@ -2,3 +2,4 @@ p TestA/g\n   TestA [slow]\n     g [slow]\n       a\n+      b\n"},
			{current: "p\n  TestA\n    g\n      a\n  TestB\n    h\n      x\n", generated: "p\n  TestA\n    g\n      a\n  TestB\n", name: "removed group section", want: "@@ -3,5 +3,3 @@ p TestB\n     g\n       a\n   TestB\n-    h\n-      x\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "tests.txt")
				if !tc.missing {
					if err := os.WriteFile(path, []byte(tc.current), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				got, err := spec.DiffContract(path, []byte(tc.generated))
				if err != nil {
					t.Fatal(err)
				}
				if tc.want != "" {
					name := filepath.ToSlash(path)
					tc.want = "--- " + name + "\n+++ " + name + " (generated)\n" + tc.want
				}
				if string(got) != tc.want {
					t.Fatalf("diff =\n%s\nwant\n%s", got, tc.want)
				}
				current, readErr := os.ReadFile(path)
				if tc.missing {
					if !os.IsNotExist(readErr) {
						t.Fatalf("diff created file: %v", readErr)
					}
				} else if readErr != nil || string(current) != tc.current {
					t.Fatalf("diff modified file: %q, %v", current, readErr)
				}
			})
		}
	})
}
