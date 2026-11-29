package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitRepo(t *testing.T) func(files map[string]string) string {
	t.Helper()
	for _, key := range []string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE", "GIT_OBJECT_DIRECTORY", "GIT_PREFIX"} {
		if value, ok := os.LookupEnv(key); ok {
			os.Unsetenv(key)
			t.Cleanup(func() { os.Setenv(key, value) })
		}
	}
	t.Chdir(t.TempDir())
	run := func(args ...string) string {
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "-b", "main")
	run("config", "user.name", "Test")
	run("config", "user.email", "test@example.com")
	run("config", "commit.gpgsign", "false")
	run("config", "core.hooksPath", "/dev/null")
	return func(files map[string]string) string {
		for name, content := range files {
			if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run("add", "-A")
		run("commit", "-q", "-m", "change")
		return run("rev-parse", "HEAD")
	}
}

func TestGate(t *testing.T) {
	t.Run("verify", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			name    string
			review  string
			approve string
			verify  string
			base    string
			want    string
		}{
			{name: "unreviewed", verify: "code", want: "not reviewed"},
			{name: "reviewed without contract change", review: "code", verify: "code"},
			{name: "contract change needs approval", review: "contract", verify: "contract", want: "needs human approval"},
			{name: "approved contract", review: "contract", approve: "contract", verify: "contract"},
			{name: "approval carries to later commits", review: "later", approve: "contract", verify: "later"},
			{name: "approval of other contents", review: "changed again", approve: "contract", verify: "changed again", want: "needs human approval"},
			{name: "review narrower than base", review: "later", base: "contract", approve: "contract", verify: "later", want: "review covers"},
			{name: "explicit base uses merge base", review: "code", base: "side", verify: "code"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				commit := gitRepo(t)
				shas := map[string]string{}
				shas["root"] = commit(map[string]string{"contract/tests.txt": "a\n", "main.go": "package main\n"})
				shas["code"] = commit(map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
				shas["contract"] = commit(map[string]string{"contract/tests.txt": "a\nb\n"})
				shas["later"] = commit(map[string]string{"main.go": "package main\n\nfunc main() { _ = 1 }\n"})
				shas["changed again"] = commit(map[string]string{"contract/tests.txt": "a\nb\nc\n"})
				if out, err := exec.Command("git", "branch", "side", shas["root"]).CombinedOutput(); err != nil {
					t.Fatalf("git branch: %v\n%s", err, out)
				}
				shas["side"] = "side"
				if tc.review != "" {
					base := shas["root"]
					if tc.base != "" && tc.base != "side" {
						base = shas[tc.base]
					}
					tree, err := treeOf(shas[tc.review])
					if err != nil {
						t.Fatal(err)
					}
					if err := writeNote(&note{Version: 1, Commit: shas[tc.review], Tree: tree, Base: base, Reviewed: true, Findings: []finding{}}); err != nil {
						t.Fatal(err)
					}
				}
				if tc.approve != "" {
					tree, err := contractTree(shas[tc.approve])
					if err != nil {
						t.Fatal(err)
					}
					if err := writeObjectNote(tree, approval{By: "Test", At: time.Unix(0, 0).UTC(), Commit: shas[tc.approve]}); err != nil {
						t.Fatal(err)
					}
				}
				base := shas["root"]
				if tc.base == "side" {
					base = "side"
				}
				err := verifyCommit(shas[tc.verify], base)
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("verifyCommit = %v; want %q", err, tc.want)
				}
			})
		}
	})
}
