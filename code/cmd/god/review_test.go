package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestReview(t *testing.T) {
	t.Run("verify", func(t *testing.T) {
		reviewed := &note{Reviewed: true}
		blocked := &note{Reviewed: true, Findings: []finding{{Severity: "advice"}, {Severity: "blocking"}}}
		tests := []struct {
			name            string
			note            *note
			contractChanged bool
			approved        *approval
			want            string
		}{
			{name: "missing", want: "not reviewed"},
			{name: "approval without review", approved: &approval{By: "a"}, contractChanged: true, want: "not reviewed"},
			{name: "pass", note: reviewed},
			{name: "advice only", note: &note{Reviewed: true, Findings: []finding{{Severity: "advice"}}}},
			{name: "blocking", note: blocked, want: "1 blocking"},
			{name: "contract unapproved", note: reviewed, contractChanged: true, want: "needs human approval"},
			{name: "contract approved", note: reviewed, contractChanged: true, approved: &approval{By: "a"}},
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
			name, reviewed, base string
			want                 bool
		}{
			{name: "whole history", reviewed: emptyTree, base: "abc", want: true},
			{name: "same base", reviewed: "abc", base: "abc", want: true},
			{name: "narrower than whole history", reviewed: "abc", base: emptyTree},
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
			{name: "findings", out: `{"is_error":false,"total_cost_usd":0.5,"modelUsage":{"m":{}},"structured_output":{"summary":"s","findings":[{"severity":"blocking","file":"a.go","line":3,"message":"bug"}]}}`, want: &note{Version: 1, Reviewer: "claude m", CostUSD: 0.5, Summary: "s", Reviewed: true, Findings: []finding{{"blocking", "a.go", 3, "bug"}}}},
			{name: "clean", out: `{"structured_output":{"summary":"s","findings":null}}`, want: &note{Version: 1, Reviewer: "claude", Summary: "s", Reviewed: true, Findings: []finding{}}},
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
			name      string
			questions string
			messages  string
			diff      string
			truncated bool
		}{
			{name: "small", diff: "+x"},
			{name: "checklist", questions: "Can it be simpler?", diff: "+x"},
			{name: "commit messages", messages: "spec: mark slow groups", diff: "+x"},
			{name: "large", diff: strings.Repeat("+x\n", maxDiffBytes), truncated: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got := prompt("sha", "base", tc.questions, tc.messages, tc.diff)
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
			name      string
			input     string
			want      []push
			wantError bool
		}{
			{name: "empty"},
			{name: "branch", input: "refs/heads/x " + sha + " refs/heads/x " + other + "\n", want: []push{{"refs/heads/x", sha, "refs/heads/x", other}}},
			{name: "new branch", input: "refs/heads/x " + sha + " refs/heads/x " + zeroSHA + "\n", want: []push{{"refs/heads/x", sha, "refs/heads/x", zeroSHA}}},
			{name: "deletion", input: "(delete) " + zeroSHA + " refs/heads/x " + other + "\n"},
			{name: "notes", input: notesRef + " " + sha + " " + notesRef + " " + other + "\n"},
			{name: "malformed", input: "refs/heads/x " + sha + "\n", wantError: true},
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
	t.Run("claude edit", func(t *testing.T) {
		tests := []struct {
			name      string
			input     string
			wantError bool
		}{
			{name: "markdown skipped", input: `{"tool_input":{"file_path":"README.md"}}`},
			{name: "no path skipped", input: `{"tool_input":{}}`},
			{name: "bad input", input: `nope`, wantError: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if err := claudeEdit(strings.NewReader(tc.input)); (err != nil) != tc.wantError {
					t.Fatalf("error = %v; want error %v", err, tc.wantError)
				}
			})
		}
	})
	t.Run("optional argument", func(t *testing.T) {
		tests := []struct {
			name string
			args []string
			want string
		}{
			{name: "missing", args: []string{"prepare-commit-msg", "file"}},
			{name: "present", args: []string{"prepare-commit-msg", "file", "message"}, want: "message"},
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
