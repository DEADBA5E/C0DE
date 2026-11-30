package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestReview(t *testing.T) {
	t.Run("verify", func(t *testing.T) {
		reviewed := &note{Reviewed: true}
		blocked := &note{Findings: []finding{{Severity: "advice"}, {Severity: "blocking"}}, Reviewed: true}
		tests := []struct {
			approved        *approval
			contractChanged bool
			name            string
			note            *note
			want            string
		}{
			{name: "missing", want: "not reviewed"},
			{approved: &approval{By: "a"}, contractChanged: true, name: "approval without review", want: "not reviewed"},
			{name: "pass", note: reviewed},
			{name: "advice only", note: &note{Findings: []finding{{Severity: "advice"}}, Reviewed: true}},
			{name: "blocking", note: blocked, want: "1 blocking"},
			{contractChanged: true, name: "contract unapproved", note: reviewed, want: "need human approval"},
			{approved: &approval{By: "a"}, contractChanged: true, name: "contract approved", note: reviewed},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				err := verify(tc.note, tc.contractChanged, tc.approved)
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("verify = %v; want %q", err, tc.want)
				}
			})
		}
	})
	t.Run("coverage", func(t *testing.T) {
		tests := []struct {
			base, name, reviewed string
			want                 bool
		}{
			{base: "abc", name: "whole history", reviewed: emptyTree, want: true},
			{base: "abc", name: "same base", reviewed: "abc", want: true},
			{base: emptyTree, name: "narrower than whole history", reviewed: "abc"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := covers(tc.reviewed, tc.base); got != tc.want {
					t.Fatalf("covers(%s, %s) = %v; want %v", tc.reviewed, tc.base, got, tc.want)
				}
			})
		}
	})
	t.Run("reviewer output", func(t *testing.T) {
		tests := []struct {
			name      string
			out       string
			want      *note
			wantError string
		}{
			{name: "findings", out: `{"is_error":false,"total_cost_usd":0.5,"modelUsage":{"m":{}},"structured_output":{"summary":"s","findings":[{"severity":"blocking","file":"a.go","line":3,"message":"bug"}]}}`, want: &note{CostUSD: 0.5, Findings: []finding{{File: "a.go", Line: 3, Message: "bug", Severity: "blocking"}}, Reviewed: true, Reviewer: "claude m", Summary: "s", Version: 1}},
			{name: "clean", out: `{"structured_output":{"summary":"s","findings":null}}`, want: &note{Findings: []finding{}, Reviewed: true, Reviewer: "claude", Summary: "s", Version: 1}},
			{name: "error result", out: `{"is_error":true,"result":"budget"}`, wantError: "budget"},
			{name: "no structured output", out: `{"result":"text"}`, wantError: "reviewer failed"},
			{name: "not json", out: `oops`, wantError: "parse claude output"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := parseReviewer([]byte(tc.out))
				if tc.wantError != "" {
					if err == nil || !strings.Contains(err.Error(), tc.wantError) {
						t.Fatalf("error = %v; want %q", err, tc.wantError)
					}
					return
				}
				if err != nil || !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("note = %+v, %v; want %+v", got, err, tc.want)
				}
			})
		}
	})
	t.Run("prompt", func(t *testing.T) {
		tests := []struct {
			diff      string
			messages  string
			name      string
			questions string
			truncated bool
		}{
			{diff: "+x", name: "small"},
			{diff: "+x", name: "checklist", questions: "Can it be simpler?"},
			{diff: "+x", messages: "spec: mark slow groups", name: "commit messages"},
			{diff: strings.Repeat("+x\n", maxDiffBytes), name: "large", truncated: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got := prompt("sha", "base", checklist, tc.questions, tc.messages, tc.diff)
				if !strings.Contains(got, "Review commit sha against base base") || !strings.Contains(got, "independent code reviewer") {
					t.Fatalf("prompt is missing its header or instructions")
				}
				if strings.Contains(got, "# Checklist (doc/review.md)") != (tc.questions != "") || !strings.Contains(got, tc.questions) {
					t.Fatalf("checklist included = %v; want %v", !(tc.questions != ""), tc.questions != "")
				}
				if strings.Contains(got, "# Commit messages") != (tc.messages != "") || !strings.Contains(got, tc.messages) {
					t.Fatalf("commit messages included = %v; want %v", !(tc.messages != ""), tc.messages != "")
				}
				if strings.Contains(got, "[diff truncated") != tc.truncated || len(got) > maxDiffBytes+len(instructions)+1024 {
					t.Fatalf("truncated = %v; want %v (length %d)", !tc.truncated, tc.truncated, len(got))
				}
			})
		}
	})
}

func TestHooks(t *testing.T) {
	t.Run("pre-push input", func(t *testing.T) {
		sha, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
		tests := []struct {
			input     string
			name      string
			want      []push
			wantError bool
		}{
			{name: "empty"},
			{input: "refs/heads/x " + sha + " refs/heads/x " + other + "\n", name: "branch", want: []push{{"refs/heads/x", sha, "refs/heads/x", other}}},
			{input: "refs/heads/x " + sha + " refs/heads/x " + zeroSHA + "\n", name: "new branch", want: []push{{"refs/heads/x", sha, "refs/heads/x", zeroSHA}}},
			{input: "(delete) " + zeroSHA + " refs/heads/x " + other + "\n", name: "deletion"},
			{input: notesRef + " " + sha + " " + notesRef + " " + other + "\n", name: "notes"},
			{input: "refs/heads/x " + sha + "\n", name: "malformed", wantError: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := parsePush(strings.NewReader(tc.input))
				if (err != nil) != tc.wantError {
					t.Fatalf("error = %v; want error %v", err, tc.wantError)
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("pushes = %q; want %q", got, tc.want)
				}
			})
		}
	})
	t.Run("agent edits", func(t *testing.T) {
		tests := []struct {
			input     string
			name      string
			want      []string
			wantError bool
		}{
			{input: `{"tool_input":{"file_path":"api/tasks.go"}}`, name: "claude edit", want: []string{"api/tasks.go"}},
			{input: `{"tool_input":{}}`, name: "no path"},
			{input: `{"tool_input":{"command":"*** Begin Patch\n*** Update File: ui/page.gox\n@@\n-a\n+b\n*** Add File: db/migrations/00002_tags.sql\n+x\n*** Delete File: old.go\n*** Update File: notes.txt\n*** Move to: notes.go\n*** End Patch"}}`, name: "codex patch", want: []string{"ui/page.gox", "db/migrations/00002_tags.sql", "notes.txt", "notes.go"}},
			{input: `nope`, name: "bad input", wantError: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := editedPaths(strings.NewReader(tc.input))
				if (err != nil) != tc.wantError || !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("editedPaths = %q, %v; want %q, error %v", got, err, tc.want, tc.wantError)
				}
			})
		}
	})
	t.Run("remote paths", func(t *testing.T) {
		tests := []struct {
			name string
			path string
			want string
		}{
			{name: "home relative with spaces", path: "~/Library/Group Containers/agent.sock", want: `"$HOME"/'Library/Group Containers/agent.sock'`},
			{name: "absolute", path: "/tmp/agent.sock", want: `'/tmp/agent.sock'`},
			{name: "quote", path: "/tmp/it's.sock", want: `'/tmp/it'\''s.sock'`},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := remotePath(tc.path); got != tc.want {
					t.Fatalf("remotePath(%q) = %s; want %s", tc.path, got, tc.want)
				}
			})
		}
	})
	t.Run("signer principal", func(t *testing.T) {
		signers := "a@example.com namespaces=\"god-contract\" ssh-ed25519 AAAA1\nb@example.com,c@example.com ssh-ed25519 AAAA2\n# d@example.com ssh-ed25519 AAAA3\ne@example.com ssh-ed25519 AAAA4 e@host\n"
		tests := []struct {
			key  string
			name string
			want string
		}{
			{key: "AAAA1", name: "with options", want: "a@example.com"},
			{key: "AAAA2", name: "first of several principals", want: "b@example.com"},
			{key: "AAAA3", name: "commented out"},
			{key: "AAAA4", name: "trailing key comment", want: "e@example.com"},
			{key: "AAAA9", name: "unknown key"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := principalFor(signers, tc.key); got != tc.want {
					t.Fatalf("principalFor(%q) = %q; want %q", tc.key, got, tc.want)
				}
			})
		}
	})
	t.Run("unstaged", func(t *testing.T) {
		tests := []struct {
			name   string
			status string
			want   bool
		}{
			{name: "clean"},
			{name: "staged only", status: "M  a.go\nA  b.go"},
			{name: "modified after staging", status: "MM a.go", want: true},
			{name: "unstaged change", status: " M a.go", want: true},
			{name: "untracked", status: "?? c.go", want: true},
			{name: "deleted in worktree", status: " D a.go", want: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := unstaged(tc.status); got != tc.want {
					t.Fatalf("unstaged(%q) = %v; want %v", tc.status, got, tc.want)
				}
			})
		}
	})
	t.Run("optional argument", func(t *testing.T) {
		tests := []struct {
			args []string
			name string
			want string
		}{
			{args: []string{"prepare-commit-msg", "file"}, name: "missing"},
			{args: []string{"prepare-commit-msg", "file", "message"}, name: "present", want: "message"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := argAt(tc.args, 2); got != tc.want {
					t.Fatalf("argAt = %q; want %q", got, tc.want)
				}
			})
		}
	})
	t.Run("shim", func(t *testing.T) {
		tests := []struct{ name, want string }{
			{name: "commit-msg", want: "#!/bin/sh\nexec god hook commit-msg \"$@\"\n"},
			{name: "pre-commit", want: "#!/bin/sh\nexec god hook pre-commit \"$@\"\n"},
			{name: "pre-push", want: "#!/bin/sh\nexec god hook pre-push \"$@\"\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := shim(tc.name); got != tc.want {
					t.Fatalf("shim = %q; want %q", got, tc.want)
				}
			})
		}
	})
}
