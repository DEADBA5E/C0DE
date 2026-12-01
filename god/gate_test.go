package god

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
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Chdir(t.TempDir())
	saved := modules
	t.Cleanup(func() { modules = saved })
	modules = []string{".", "code"}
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

func testKey(t *testing.T, name string) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", path).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	public, err := os.ReadFile(path + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	return path, strings.TrimSpace(string(public))
}

func approveWith(t *testing.T, key, sha, contractOf, base string) {
	t.Helper()
	if out, err := exec.Command("git", "config", "god.approvalKey", key).CombinedOutput(); err != nil {
		t.Fatalf("git config: %v\n%s", err, out)
	}
	paths, err := protectedPaths(base, sha)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := contractTree(sha, paths)
	if err != nil {
		t.Fatal(err)
	}
	by, err := signer(sha)
	if err != nil {
		t.Fatal(err)
	}
	from, err := contractTree(base, paths)
	if err != nil {
		t.Fatal(err)
	}
	a := approval{At: time.Unix(0, 0).UTC(), By: by, Commit: sha, Contract: signed, From: from}
	if a.Signature, err = sign(a); err != nil {
		t.Fatal(err)
	}
	tree, err := contractTree(contractOf, paths)
	if err != nil {
		t.Fatal(err)
	}
	a.Contract = tree
	if err := writeObjectNote(tree, a); err != nil {
		t.Fatal(err)
	}
}

func TestGate(t *testing.T) {
	t.Run("verify", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			approve   string
			base      string
			forge     bool
			from      string
			name      string
			noSigners bool
			review    string
			signer    string
			summary   string
			verify    string
			want      string
		}{
			{name: "unreviewed", verify: "code", want: "not reviewed"},
			{name: "reviewed without contract change", review: "code", verify: "code"},
			{name: "contract change needs approval", review: "contract", verify: "contract", want: "need human approval"},
			{approve: "contract", name: "approved contract", review: "contract", verify: "contract"},
			{approve: "contract", name: "approval carries to later commits", review: "later", verify: "later"},
			{approve: "contract", name: "approval of other contents", review: "changed again", verify: "changed again", want: "need human approval"},
			{approve: "contract", base: "contract", name: "review narrower than base", review: "later", verify: "later", want: "review covers"},
			{base: "side", name: "explicit base uses merge base", review: "code", verify: "code"},
			{approve: "contract", name: "unknown signer", review: "contract", signer: "other", verify: "contract", want: "not signed by an allowed signer"},
			{approve: "adds signer", name: "change adds its own signer", review: "adds signer", signer: "other", verify: "adds signer", want: "not signed by an allowed signer"},
			{approve: "contract", forge: true, name: "signature for other contents", review: "changed again", verify: "changed again", want: "not signed by an allowed signer"},
			{name: "approvals off without signers on the base", noSigners: true, review: "contract", summary: "-b", verify: "contract"},
			{name: "added tests need no approval", review: "added tests", summary: "+c", verify: "added tests"},
			{name: "added schema needs approval", review: "added schema", verify: "added schema", want: "need human approval"},
			{name: "new group over old tests needs approval", review: "regrouped tests", verify: "regrouped tests", want: "need human approval"},
			{name: "added api needs approval", review: "added api", verify: "added api", want: "need human approval"},
			{name: "workflow change needs approval", review: "workflow", verify: "workflow", want: "need human approval"},
			{approve: "workflow", name: "approved workflow change", review: "workflow", verify: "workflow"},
			{name: "signer change needs approval", review: "signer only", verify: "signer only", want: "need human approval"},
			{approve: "changed again", from: "contract", name: "approval from another base", review: "changed again", verify: "changed again", want: "from another base"},
			{approve: "contract", base: "revoked", name: "signer revoked on the base branch", review: "contract", verify: "contract", want: "not signed by an allowed signer"},
			{name: "nested module schema needs approval", review: "nested schema", verify: "nested schema", want: "need human approval"},
			{approve: "nested schema", name: "approved nested module schema", review: "nested schema", verify: "nested schema"},
			{name: "added tests in two modules need no approval", review: "added tests in two modules", summary: "+  r", verify: "added tests in two modules"},
			{name: "removed nested module test needs approval", review: "removed nested test", verify: "removed nested test", want: "need human approval"},
			{name: "module dropped from go.work keeps its contract protected", review: "dropped module", verify: "dropped module", want: "need human approval"},
			{name: "contract command is not a contract", review: "contract command", verify: "contract command"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				commit := gitRepo(t)
				trusted, trustedPublic := testKey(t, "trusted")
				other, otherPublic := testKey(t, "other")
				signers := map[string]string{".github/allowed_signers": "test@example.com namespaces=\"god-contract\" " + trustedPublic + "\n"}
				root := map[string]string{"app/contract/db.sql": "CREATE TABLE p (\n  id INTEGER\n);\n", "app/contract/tests.txt": "p\n  q\n", "contract/db.sql": "CREATE TABLE a (\n  id INTEGER\n);\n", "contract/tests.txt": "a\nb\n  x\n", "go.work": "go 1.27\n\nuse (\n\t.\n\t./app\n)\n", "main.go": "package main\n"}
				contract := map[string]string{"contract/tests.txt": "a\nc\n  x\n"}
				switch {
				case tc.noSigners:
					contract[".github/allowed_signers"] = signers[".github/allowed_signers"]
				default:
					root[".github/allowed_signers"] = signers[".github/allowed_signers"]
				}
				shas := map[string]string{}
				shas["root"] = commit(root)
				shas["code"] = commit(map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
				shas["contract"] = commit(contract)
				shas["later"] = commit(map[string]string{"main.go": "package main\n\nfunc main() { _ = 1 }\n"})
				shas["changed again"] = commit(map[string]string{"contract/tests.txt": "a\nc\n  x\nd\n"})
				shas["adds signer"] = commit(map[string]string{".github/allowed_signers": signers[".github/allowed_signers"] + "test@example.com namespaces=\"god-contract\" " + otherPublic + "\n", "contract/tests.txt": "a\nc\n  x\nd\ne\n"})
				if out, err := exec.Command("git", "checkout", "-q", "-b", "workflow", shas["root"]).CombinedOutput(); err != nil {
					t.Fatalf("git checkout: %v\n%s", err, out)
				}
				shas["workflow"] = commit(map[string]string{".github/workflows/gate.yml": "on: push\n"})
				for name, files := range map[string]map[string]string{
					"added api":                  {"contract/api.yaml": "paths: {}\n"},
					"added schema":               {"contract/db.sql": "CREATE TABLE a (\n  id INTEGER\n);\n\nCREATE TABLE b (\n  id INTEGER\n);\n"},
					"added tests":                {"contract/tests.txt": "a\nb\n  w\n  x\nc\n"},
					"added tests in two modules": {"app/contract/tests.txt": "p\n  q\n  r\n", "contract/tests.txt": "a\nb\n  x\nc\n"},
					"contract command":           {"app/cmd/contract/main.go": "package main\n"},
					"dropped module":             {"app/contract/db.sql": "CREATE TABLE p (\n  id TEXT\n);\n", "go.work": "go 1.27\n\nuse .\n"},
					"nested schema":              {"app/contract/db.sql": "CREATE TABLE p (\n  id TEXT\n);\n"},
					"regrouped tests":            {"contract/tests.txt": "a\nb\n  g\n    x\n"},
					"removed nested test":        {"app/contract/tests.txt": "p\n"},
				} {
					if out, err := exec.Command("git", "checkout", "-q", "-B", strings.ReplaceAll(name, " ", "-"), shas["root"]).CombinedOutput(); err != nil {
						t.Fatalf("git checkout: %v\n%s", err, out)
					}
					shas[name] = commit(files)
				}
				if out, err := exec.Command("git", "checkout", "-q", "-b", "signer-only", shas["root"]).CombinedOutput(); err != nil {
					t.Fatalf("git checkout: %v\n%s", err, out)
				}
				shas["signer only"] = commit(map[string]string{".github/allowed_signers": signers[".github/allowed_signers"] + "other@example.com " + otherPublic + "\n"})
				if out, err := exec.Command("git", "checkout", "-q", "main").CombinedOutput(); err != nil {
					t.Fatalf("git checkout: %v\n%s", err, out)
				}
				if out, err := exec.Command("git", "branch", "side", shas["root"]).CombinedOutput(); err != nil {
					t.Fatalf("git branch: %v\n%s", err, out)
				}
				shas["side"] = "side"
				if out, err := exec.Command("git", "checkout", "-q", "-b", "revoked", shas["root"]).CombinedOutput(); err != nil {
					t.Fatalf("git checkout: %v\n%s", err, out)
				}
				shas["revoked"] = commit(map[string]string{".github/allowed_signers": "test@example.com namespaces=\"god-contract\" " + otherPublic + "\n"})
				if out, err := exec.Command("git", "checkout", "-q", "main").CombinedOutput(); err != nil {
					t.Fatalf("git checkout: %v\n%s", err, out)
				}
				if tc.review != "" {
					base := shas["root"]
					if tc.base == "contract" {
						base = shas[tc.base]
					}
					tree, err := treeOf(shas[tc.review])
					if err != nil {
						t.Fatal(err)
					}
					if err := writeNote(&note{Base: base, Commit: shas[tc.review], Findings: []finding{}, Reviewed: true, Tree: tree, Version: 1}); err != nil {
						t.Fatal(err)
					}
				}
				if tc.approve != "" {
					key := trusted
					if tc.signer == "other" {
						key = other
					}
					approved := shas[tc.approve]
					if tc.forge {
						approved = shas[tc.verify]
					}
					from := shas["root"]
					if tc.from != "" {
						from = shas[tc.from]
					}
					approveWith(t, key, shas[tc.approve], approved, from)
				}
				base := shas["root"]
				switch tc.base {
				case "side", "revoked":
					base = tc.base
				}
				summary := filepath.Join(t.TempDir(), "summary.md")
				t.Setenv("GITHUB_ACTIONS", "true")
				t.Setenv("GITHUB_STEP_SUMMARY", summary)
				err := verifyCommit(shas[tc.verify], base)
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("verifyCommit = %v; want %q", err, tc.want)
				}
				if tc.summary != "" {
					written, err := os.ReadFile(summary)
					if err != nil || !strings.Contains(string(written), tc.summary) {
						t.Fatalf("job summary = %q, %v; want it to contain %q", written, err, tc.summary)
					}
				}
			})
		}
	})
}

func TestAmend(t *testing.T) {
	t.Run("commit message", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			amend    bool
			first    bool
			message  string
			name     string
			previous string
			staged   string
			stale    bool
			want     string
		}{
			{amend: true, message: "spec: reject guards\n", name: "amend keeps the amended commit's areas", previous: "code/spec/a.go", staged: "code/cmd/god/b.go"},
			{message: "spec: reject guards\n", name: "new commit cannot claim earlier areas", previous: "code/spec/a.go", staged: "code/cmd/god/b.go", want: "area \"spec\" is not changed"},
			{message: "spec: reword the title\n", name: "reword with nothing staged", previous: "code/spec/a.go"},
			{first: true, message: "spec: start\n", name: "first commit", staged: "code/spec/a.go"},
			{message: "spec: reject guards\n", name: "stale marker is cleared", previous: "code/spec/a.go", staged: "code/cmd/god/b.go", stale: true, want: "area \"spec\" is not changed"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				commit := gitRepo(t)
				if !tc.first {
					commit(map[string]string{"README.md": "x\n"})
					commit(map[string]string{tc.previous: "1\n"})
				}
				if tc.staged != "" {
					if err := os.MkdirAll(filepath.Dir(tc.staged), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(tc.staged, []byte("2\n"), 0o644); err != nil {
						t.Fatal(err)
					}
					if out, err := exec.Command("git", "add", "-A").CombinedOutput(); err != nil {
						t.Fatalf("git add: %v\n%s", err, out)
					}
				}
				file := filepath.Join(t.TempDir(), "COMMIT_EDITMSG")
				if err := os.WriteFile(file, []byte(tc.message), 0o644); err != nil {
					t.Fatal(err)
				}
				if tc.amend {
					marker, err := amendMarker()
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(marker, nil, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if tc.stale {
					marker, err := amendMarker()
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(marker, nil, 0o644); err != nil {
						t.Fatal(err)
					}
					if err := prepareCommitMsg(file, "message", ""); err != nil {
						t.Fatal(err)
					}
				}
				err := commitMsg(file)
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("commitMsg = %v; want %q", err, tc.want)
				}
			})
		}
	})
}

func TestCommits(t *testing.T) {
	t.Run("range", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			author   string
			config   string
			messages []string
			name     string
			spaced   bool
			want     string
		}{
			{messages: []string{"spec: add a check\n"}, name: "good"},
			{messages: []string{"spec: add a check\n", "Fix things.\n"}, name: "one bad", want: "1 of the commits"},
			{messages: []string{"errs: claim another area\n"}, name: "area from the commit's own files", want: "area \"errs\" is not changed"},
			{messages: []string{"contract: add a test\n"}, name: "contract needs no trailer"},
			{author: "dependabot[bot] <bot@example.com>", messages: []string{"Bump x from 1 to 2\n"}, name: "skipped author"},
			{config: `{"commits": {"areas": false}}`, messages: []string{"Fix things\n"}, name: "base config"},
			{messages: []string{"Turn off areas in config\n"}, name: "change cannot loosen its own check", want: "must start with \"area: \""},
			{messages: []string{"doc: add a spaced file\n"}, name: "path with spaces", spaced: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				files := map[string]string{"README.md": "x\n"}
				if tc.config != "" {
					files[configFile] = tc.config
				}
				gitRepo(t)(files)
				run := func(args ...string) {
					if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
						t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
					}
				}
				base, err := resolve("HEAD")
				if err != nil {
					t.Fatal(err)
				}
				for i, message := range tc.messages {
					file, content := "code/spec/spec.go", strings.Repeat("x", i+1)
					switch {
					case strings.Contains(message, "contract"):
						file = "contract/tests.txt"
					case strings.Contains(message, "config"):
						file, content = configFile, `{"commits": {"areas": false}}`
					case tc.spaced:
						file = "doc/release notes.md"
					}
					if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
						t.Fatal(err)
					}
					run("add", "-A")
					args := []string{"commit", "-q", "-m", message}
					if tc.author != "" {
						args = append(args, "--author", tc.author)
					}
					run(args...)
				}
				run("checkout", "-q", "-b", "side", base)
				run("commit", "-q", "--allow-empty", "-m", "all: side work\n")
				run("checkout", "-q", "main")
				run("merge", "-q", "--no-edit", "side")
				err = commitsCmd([]string{"-base", base, "HEAD"})
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("commitsCmd = %v; want %q", err, tc.want)
				}
			})
		}
	})
}

func TestNotes(t *testing.T) {
	t.Run("lookup", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			name string
			ref  string
			want bool
		}{
			{name: "own reviews", ref: notesRef, want: true},
			{name: "fetched reviews", ref: fetchedNotesRef, want: true},
			{name: "other notes", ref: "refs/notes/commits"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				sha := gitRepo(t)(map[string]string{"README.md": "x\n"})
				tree, err := treeOf(sha)
				if err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command("git", "notes", "--ref="+tc.ref, "add", "-m", `{"reviewed":true}`, tree).CombinedOutput(); err != nil {
					t.Fatalf("git notes: %v\n%s", err, out)
				}
				n, err := readNote(tree)
				if err != nil || (n != nil && n.Reviewed) != tc.want {
					t.Fatalf("readNote = %+v, %v; want reviewed %v", n, err, tc.want)
				}
			})
		}
	})
}
