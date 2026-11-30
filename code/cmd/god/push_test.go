package main

import (
	"os/exec"
	"reflect"
	"testing"
)

func TestPushRemote(t *testing.T) {
	t.Run("config", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			config map[string]string
			name   string
			want   string
		}{
			{name: "origin fallback", want: "origin"},
			{config: map[string]string{"branch.main.remote": "upstream"}, name: "branch remote", want: "upstream"},
			{config: map[string]string{"branch.main.remote": "upstream", "remote.pushDefault": "fork"}, name: "push default wins", want: "fork"},
			{config: map[string]string{"branch.main.pushRemote": "mine", "remote.pushDefault": "fork"}, name: "branch push remote wins", want: "mine"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				gitRepo(t)(map[string]string{"README.md": "x\n"})
				if out, err := exec.Command("git", "remote", "add", "origin", "https://example.com/x.git").CombinedOutput(); err != nil {
					t.Fatalf("git remote: %v\n%s", err, out)
				}
				for key, value := range tc.config {
					if out, err := exec.Command("git", "config", key, value).CombinedOutput(); err != nil {
						t.Fatalf("git config: %v\n%s", err, out)
					}
				}
				remote, _, err := pushTargets(nil)
				if err != nil || remote != tc.want {
					t.Fatalf("pushTargets() = %q, %v; want %q", remote, err, tc.want)
				}
			})
		}
	})
}

func TestPush(t *testing.T) {
	t.Run("targets", func(t *testing.T) {
		tests := []struct {
			args       []string
			name       string
			wantRemote string
			wantRevs   []string
		}{
			{args: []string{"origin"}, name: "remote only", wantRemote: "origin", wantRevs: []string{"HEAD"}},
			{args: []string{"-u", "origin", "feature"}, name: "branch", wantRemote: "origin", wantRevs: []string{"feature"}},
			{args: []string{"origin", "+feature:main", "other"}, name: "refspecs", wantRemote: "origin", wantRevs: []string{"feature", "other"}},
			{args: []string{"origin", ":gone"}, name: "deletion", wantRemote: "origin"},
			{args: []string{"origin", "--delete", "feature"}, name: "delete flag", wantRemote: "origin"},
			{args: []string{"-o", "ci.skip", "upstream"}, name: "flag value", wantRemote: "upstream", wantRevs: []string{"HEAD"}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				remote, revs, err := pushTargets(tc.args)
				if err != nil || remote != tc.wantRemote || !reflect.DeepEqual(revs, tc.wantRevs) {
					t.Fatalf("pushTargets(%q) = %q, %q, %v; want %q, %q", tc.args, remote, revs, err, tc.wantRemote, tc.wantRevs)
				}
			})
		}
	})
}

func TestUpstream(t *testing.T) {
	t.Run("args", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			args   []string
			config map[string]string
			name   string
			want   []string
		}{
			{name: "new branch", want: []string{"-u", "origin", "HEAD"}},
			{args: []string{"fork"}, name: "new branch to a remote", want: []string{"-u", "fork", "HEAD"}},
			{args: []string{"--force-with-lease"}, name: "new branch with a flag", want: []string{"-u", "--force-with-lease", "origin", "HEAD"}},
			{config: map[string]string{"branch.main.merge": "refs/heads/main"}, name: "tracking branch"},
			{config: map[string]string{"remote.pushDefault": "fork"}, name: "push default"},
			{config: map[string]string{"branch.main.pushRemote": "fork"}, name: "branch push remote"},
			{args: []string{"--all"}, name: "all branches", want: []string{"--all"}},
			{args: []string{"--tags", "origin"}, name: "tags", want: []string{"--tags", "origin"}},
			{args: []string{"--repo", "fork"}, name: "repo flag", want: []string{"--repo", "fork"}},
			{args: []string{"--repo=fork"}, name: "repo flag with value", want: []string{"--repo=fork"}},
			{args: []string{"origin", "feature"}, name: "explicit refspec", want: []string{"origin", "feature"}},
			{args: []string{"origin", "--delete", "feature"}, name: "deletion", want: []string{"origin", "--delete", "feature"}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				gitRepo(t)(map[string]string{"README.md": "x\n"})
				for key, value := range tc.config {
					if out, err := exec.Command("git", "config", key, value).CombinedOutput(); err != nil {
						t.Fatalf("git config: %v\n%s", err, out)
					}
				}
				remote := "origin"
				if positional := pushArgs(tc.args); len(positional) > 0 {
					remote = positional[0]
				}
				if got := withUpstream(tc.args, remote); !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("withUpstream(%q) = %q; want %q", tc.args, got, tc.want)
				}
			})
		}
	})
}
