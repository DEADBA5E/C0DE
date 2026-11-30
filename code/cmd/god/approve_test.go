package main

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
				base := commit(map[string]string{"contract/api.yaml": "a\n"})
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
				err = approveCmd(append([]string{"-base", base}, tc.args(p.id())...))
				a, readErr := readApproval(sha)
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
}
