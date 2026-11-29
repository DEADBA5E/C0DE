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
