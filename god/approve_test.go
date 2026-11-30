package god

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestColorFlag(t *testing.T) {
	t.Run("outputs", func(t *testing.T) {
		tests := []struct {
			name     string
			noColor  string
			terminal bool
			want     string
		}{
			{name: "pipe", want: "--no-color"},
			{name: "terminal", terminal: true, want: "--color=always"},
			{name: "terminal with NO_COLOR", noColor: "1", terminal: true, want: "--no-color"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Setenv("NO_COLOR", tc.noColor)
				if got := colorFlag(tc.terminal); got != tc.want {
					t.Fatalf("colorFlag(%t) = %q; want %q", tc.terminal, got, tc.want)
				}
			})
		}
	})
}

func TestApprove(t *testing.T) {
	t.Run("flow", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			args    func(id string) []string
			name    string
			tty     bool
			wantErr string
			yes     bool
		}{
			{args: func(id string) []string { return []string{"-diff", id} }, name: "shown diff"},
			{args: func(id string) []string { return []string{"-diff", id[:12]} }, name: "short id", wantErr: "is not the current diff"},
			{args: func(string) []string { return []string{"-diff", strings.Repeat("0", 64)} }, name: "stale diff", wantErr: "is not the current diff"},
			{args: func(string) []string { return nil }, name: "no terminal", wantErr: "no terminal to confirm on"},
			{args: func(string) []string { return nil }, name: "terminal yes", tty: true, yes: true},
			{args: func(string) []string { return nil }, name: "terminal no", tty: true, wantErr: "not approved"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				commit := gitRepo(t)
				base := commit(map[string]string{".github/allowed_signers": "test@example.com ssh-ed25519 AAAA\n", "contract/api.yaml": "a\n"})
				sha := commit(map[string]string{".gitattributes": "contract/** -diff\n", "contract/api.yaml": "b\n"})
				key, _ := testKey(t, "approver")
				if out, err := exec.Command("git", "config", "god.approvalKey", key).CombinedOutput(); err != nil {
					t.Fatalf("git config: %v\n%s", err, out)
				}
				original := confirm
				t.Cleanup(func() { confirm = original })
				confirm = func(string) (bool, bool) { return tc.yes, tc.tty }
				if err := diffCmd([]string{"-base", base}); err != nil {
					t.Fatal(err)
				}
				p, err := pendingApproval("HEAD", base)
				if err != nil {
					t.Fatal(err)
				}
				saved, err := os.ReadFile(filepath.Join(".god", "approve", p.id()+".diff"))
				if err != nil || string(saved) != p.Diff+"\n" || !strings.Contains(p.Diff, "+b") {
					t.Fatalf("saved diff = %q, %v; want the text change in %q", saved, err, p.Diff+"\n")
				}
				paths, err := protectedPaths(base, sha)
				if err != nil {
					t.Fatal(err)
				}
				err = approveCmd(append([]string{"-base", base}, tc.args(p.id())...))
				a, readErr := readApproval(sha, paths)
				switch {
				case readErr != nil:
					t.Fatal(readErr)
				case tc.wantErr == "" && (err != nil || a == nil):
					t.Fatalf("approve = %v, approval %v; want a signed approval", err, a)
				case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr) || a != nil):
					t.Fatalf("approve = %v, approval %v; want error %q and no approval", err, a, tc.wantErr)
				}
			})
		}
	})
}

func TestNoApproval(t *testing.T) {
	t.Run("commands", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			change  map[string]string
			name    string
			signers bool
			want    string
		}{
			{change: map[string]string{"contract/api.yaml": "b\n"}, name: "approvals off", want: "approvals are off"},
			{change: map[string]string{"contract/tests.txt": "a\nb\n"}, name: "added tests", signers: true, want: "only new tests"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				commit := gitRepo(t)
				root := map[string]string{"contract/api.yaml": "a\n", "contract/tests.txt": "a\n"}
				if tc.signers {
					root[".github/allowed_signers"] = "test@example.com ssh-ed25519 AAAA\n"
				}
				base := commit(root)
				commit(tc.change)
				_, err := pendingApproval("HEAD", base)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("pendingApproval = %v; want %q", err, tc.want)
				}
				if err := diffCmd([]string{"-base", base}); err != nil {
					t.Fatalf("review diff = %v; want no error", err)
				}
				if err := approveCmd([]string{"-base", base}); err != nil {
					t.Fatalf("review approve = %v; want no error", err)
				}
			})
		}
	})
}

func TestSigner(t *testing.T) {
	t.Run("test signature", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			name    string
			signers bool
		}{
			{name: "allowed", signers: true},
			{name: "not allowed yet"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				commit := gitRepo(t)
				key, public := testKey(t, "approver")
				files := map[string]string{"README.md": "x\n"}
				if tc.signers {
					files[signersFile] = "dev@example.com " + public + "\n"
				}
				commit(files)
				if out, err := exec.Command("git", "config", "god.approvalKey", key).CombinedOutput(); err != nil {
					t.Fatalf("git config: %v\n%s", err, out)
				}
				if err := signerCmd([]string{"-test"}); err != nil {
					t.Fatal(err)
				}
				if got := allowedPrincipal("HEAD"); (got == "dev@example.com") != tc.signers {
					t.Fatalf("allowedPrincipal = %q; want allowed %t", got, tc.signers)
				}
			})
		}
	})
	t.Run("add", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			current string
			name    string
			want    func(public string) string
		}{
			{name: "new file", want: func(public string) string { return "test@example.com namespaces=\"god-contract\" " + public + "\n" }},
			{current: "other@example.com ssh-ed25519 BBBB\n", name: "keeps other signers", want: func(public string) string {
				return "other@example.com ssh-ed25519 BBBB\ntest@example.com namespaces=\"god-contract\" " + public + "\n"
			}},
			{name: "already listed", want: func(public string) string { return "me@example.com " + public + "\n" }},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				commit := gitRepo(t)
				key, public := testKey(t, "approver")
				public = strings.Join(strings.Fields(public)[:2], " ")
				files := map[string]string{"README.md": "x\n"}
				switch {
				case tc.current != "":
					files[signersFile] = tc.current
				case tc.name == "already listed":
					files[signersFile] = tc.want(public)
				}
				commit(files)
				if out, err := exec.Command("git", "config", "god.approvalKey", key).CombinedOutput(); err != nil {
					t.Fatalf("git config: %v\n%s", err, out)
				}
				if err := signerCmd([]string{"-add"}); err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(signersFile)
				if err != nil || string(got) != tc.want(public) {
					t.Fatalf("%s = %q, %v; want %q", signersFile, got, err, tc.want(public))
				}
			})
		}
	})
}
