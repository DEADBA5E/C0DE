package rnc

import (
	"strings"
	"testing"
)

func TestRNC(t *testing.T) {
	t.Run("parse", func(t *testing.T) {
		tests := []struct {
			in   string
			name string
			want string
		}{
			{in: "h1", name: "single node"},
			{in: "h1, list", name: "sequence"},
			{in: "list+", name: "one or more"},
			{in: "list*", name: "zero or more"},
			{in: "list?", name: "optional"},
			{in: "list | paragraph", name: "choice"},
			{in: "h1, (list | paragraph)+", name: "grouped choice"},
			{in: "start = h1, list+", name: "start prefix"},
			{in: "h1, table", name: "table"},
			{in: "foobar", name: "unknown node", want: `unknown node type: "foobar"`},
			{in: "(h1, list", name: "unclosed paren", want: "expected ')'"},
			{in: "", name: "empty", want: "unexpected end of pattern"},
			{in: "h1 list", name: "missing comma", want: "unexpected character at position 3"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				_, err := Parse(tc.in)
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("Parse(%q) = %v; want %q", tc.in, err, tc.want)
				}
			})
		}
	})
	t.Run("match", func(t *testing.T) {
		tests := []struct {
			md      string
			name    string
			pattern string
			want    string
		}{
			{md: "# Title\n- item\n", name: "h1 and list", pattern: "start = h1, list+"},
			{md: "# Title\n- one\n\n- two\n", name: "loose list", pattern: "start = h1, list+"},
			{md: "# Title\n", name: "missing list", pattern: "start = h1, list+", want: "expected list, got end of document"},
			{md: "## Title\n- item\n", name: "wrong heading level", pattern: "start = h1, list+", want: "expected h1, got h2"},
			{md: "# Title\n- item\n\nExtra.\n", name: "extra node", pattern: "start = h1, list", want: "unexpected paragraph at position 2"},
			{md: "# Title\n- item\n\nExtra.\n", name: "optional trailing paragraph", pattern: "start = h1, list+, paragraph?"},
			{md: "# Title\n- item\n\nOne.\n\nTwo.\n", name: "second trailing paragraph", pattern: "start = h1, list+, paragraph?", want: "unexpected paragraph at position 3"},
			{md: "# Title\nText.\n- item\n", name: "mixed choice", pattern: "start = h1, (list | paragraph)+"},
			{md: "# Title\n", name: "zero or more", pattern: "start = h1, list*"},
			{md: "## Title\n- item\n", name: "any heading", pattern: "start = heading, list"},
			{md: "# Title\n```go\nx\n```\n", name: "fenced code", pattern: "start = h1, codeblock"},
			{md: "# Title\n\n    x\n", name: "indented code", pattern: "start = h1, codeblock"},
			{md: "# Title\nText.\n", name: "paragraph for list", pattern: "start = h1, list+", want: "expected list, got paragraph"},
			{md: "# Title\n| A |\n|---|\n| 1 |\n", name: "table", pattern: "start = h1, table"},
			{md: "# Title\n- [ ] todo\n", name: "task list", pattern: "start = h1, list"},
			{md: "# Title\n- item\n\nText.\n\nTrailer: x\n", name: "repeat gives back a node", pattern: "start = h1, (paragraph | list)*, paragraph"},
			{md: "# Title\nOne.\n\nTwo.\n", name: "star then same node", pattern: "start = h1, paragraph*, paragraph"},
			{md: "# Title\n- item\n", name: "nullable repeat", pattern: "start = h1, (list?)*"},
			{md: "# Title\n\nText.\n", name: "nullable repeat rejects", pattern: "start = h1, (list?, codeblock?)+", want: "unexpected paragraph at position 1"},
			{md: "# Title\n> quote\n", name: "choice expectations", pattern: "start = h1, (list | paragraph)", want: "expected list or paragraph, got blockquote"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				pattern, err := Parse(tc.pattern)
				if err != nil {
					t.Fatal(err)
				}
				err = Match([]byte(tc.md), pattern)
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("Match(%q, %q) = %v; want %q", tc.md, tc.pattern, err, tc.want)
				}
			})
		}
	})
}
