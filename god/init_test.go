package god

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInit(t *testing.T) {
	t.Run("agents", func(t *testing.T) {
		tests := []struct {
			current string
			name    string
			want    string
		}{
			{name: "missing", want: "# AGENTS\n\n" + agentsSection},
			{current: "# Rules\n\nBe kind.\n", name: "appends", want: "# Rules\n\nBe kind.\n\n" + agentsSection},
			{current: "# Rules\n\n" + agentsStart + "\nold\n" + agentsEnd + "\nAfter.\n", name: "replaces", want: "# Rules\n\n" + agentsSection + "After.\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				var current []byte
				if tc.current != "" {
					current = []byte(tc.current)
				}
				got, err := agentsFile(current)
				if err != nil || string(got) != tc.want {
					t.Fatalf("agentsFile = %q, %v; want %q", got, err, tc.want)
				}
			})
		}
	})
	t.Run("gitignore", func(t *testing.T) {
		tests := []struct {
			current string
			name    string
			want    string
		}{
			{name: "missing", want: "/.god/\n/bin/\n"},
			{current: "/bin/\n*.db", name: "partial", want: "/bin/\n*.db\n/.god/\n"},
			{current: "/.god/\n/bin/\n", name: "complete", want: "/.god/\n/bin/\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := ensureLines("/.god/", "/bin/")([]byte(tc.current))
				if err != nil || string(got) != tc.want {
					t.Fatalf("ensureLines = %q, %v; want %q", got, err, tc.want)
				}
			})
		}
	})
	t.Run("agent hooks", func(t *testing.T) {
		tests := []struct {
			current   string
			name      string
			unchanged bool
			wantKeys  []string
		}{
			{name: "missing", wantKeys: []string{"hooks"}},
			{current: `{"model": "opus", "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "say done"}]}]}}`, name: "keeps other settings", wantKeys: []string{"hooks", "model"}},
			{current: `{"hooks": {"PostToolUse": [{"hooks": [{"command": "god hook agent-edit", "timeout": 30}]}], "Stop": [{"hooks": [{"command": "god hook agent-stop"}]}]}}`, name: "already installed", unchanged: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := agentHooks("Edit")([]byte(tc.current))
				if err != nil {
					t.Fatal(err)
				}
				if tc.unchanged {
					if string(got) != tc.current {
						t.Fatalf("agentHooks rewrote installed hooks: %s", got)
					}
					return
				}
				var settings map[string]any
				if err := json.Unmarshal(got, &settings); err != nil {
					t.Fatal(err)
				}
				for _, key := range tc.wantKeys {
					if _, ok := settings[key]; !ok {
						t.Fatalf("settings lost %q: %s", key, got)
					}
				}
				for _, command := range []string{"god hook agent-edit", "god hook agent-stop", "say done"} {
					if command == "say done" && !strings.Contains(tc.current, command) {
						continue
					}
					if !strings.Contains(string(got), command) {
						t.Fatalf("settings missing %q: %s", command, got)
					}
				}
			})
		}
	})
	t.Run("code owners", func(t *testing.T) {
		tests := []struct {
			current string
			modules []string
			name    string
			want    string
		}{
			{name: "missing", want: "/.github/ @me\n/contract/ @me\n"},
			{modules: []string{".", "app"}, name: "nested module", want: "/.github/ @me\n/contract/ @me\n/app/contract/ @me\n"},
			{current: "* @all\n/contract/ @team\n", name: "joins existing owners", want: "* @all\n/contract/ @team @me\n/.github/ @me\n"},
			{current: "/.github/ @me\n/contract/ @me\n", name: "already owner", want: "/.github/ @me\n/contract/ @me\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				modules := tc.modules
				if modules == nil {
					modules = []string{"."}
				}
				got, err := addOwner("@me", ownedPaths(modules)...)([]byte(tc.current))
				if err != nil || string(got) != tc.want {
					t.Fatalf("addOwner = %q, %v; want %q", got, err, tc.want)
				}
			})
		}
	})
	t.Run("check", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs git")
		}
		tests := []struct {
			chmod   string
			edit    string
			name    string
			owner   string
			repair  bool
			wantErr string
		}{
			{name: "fresh"},
			{name: "code owner", owner: "@octo/reviewers"},
			{name: "code owner without at", owner: "octo", wantErr: "want @user"},
			{edit: ".github/workflows/gate.yml", name: "edited workflow", wantErr: ".github/workflows/gate.yml"},
			{edit: "AGENTS.md", name: "edited agents section", wantErr: "AGENTS.md"},
			{chmod: ".githooks/pre-push", name: "hook not executable", wantErr: ".githooks/pre-push"},
			{chmod: ".githooks/pre-push", name: "init repairs hook", repair: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				gitRepo(t)
				modules = []string{"."}
				if err := os.WriteFile("go.mod", []byte("module app\n\ngo 1.27\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				var args []string
				if tc.owner != "" {
					args = []string{"-owner", tc.owner}
				}
				if err := initCmd(args); err != nil {
					if tc.wantErr != "" && strings.Contains(err.Error(), tc.wantErr) {
						return
					}
					t.Fatal(err)
				}
				if owners, _ := os.ReadFile(codeOwnersFile); tc.owner != "" && string(owners) != "/.github/ "+tc.owner+"\n/contract/ "+tc.owner+"\n" {
					t.Fatalf("%s = %q; want contract/ owned by %s", codeOwnersFile, owners, tc.owner)
				}
				if tc.edit != "" {
					data, err := os.ReadFile(tc.edit)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(tc.edit, []byte(strings.Replace(string(data), "god", "dog", 1)), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if tc.chmod != "" {
					if err := os.Chmod(tc.chmod, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if tc.repair {
					if err := initCmd(nil); err != nil {
						t.Fatal(err)
					}
				}
				err := initCheck()
				if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
					t.Fatalf("initCheck = %v; want %q", err, tc.wantErr)
				}
				if workflow, _ := os.ReadFile(filepath.Join(".github", "workflows", "check.yml")); !strings.Contains(string(workflow), "go-version-file: go.mod") {
					t.Fatalf("check.yml does not use go.mod:\n%s", workflow)
				}
			})
		}
	})
}
