package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestCommitMessage(t *testing.T) {
	t.Run("areas", func(t *testing.T) {
		tests := []struct {
			name  string
			files []string
			want  []string
		}{
			{name: "package", files: []string{"code/spec/spec.go"}, want: []string{"spec"}},
			{name: "nested package", files: []string{"code/cmd/god/main.go", "code/cmd/god/hooks.go"}, want: []string{"cmd/god"}},
			{name: "testdata belongs to its package", files: []string{"code/spec/testdata/src/shape/shape_test.go"}, want: []string{"spec"}},
			{name: "module root", files: []string{"code/go.mod"}, want: []string{"code"}},
			{name: "top-level directory", files: []string{"doc/review.md", "contract/tests.txt"}, want: []string{"contract", "doc"}},
			{name: "root file", files: []string{"README.md"}, want: []string{"all"}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := areas(tc.files); !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("areas(%q) = %q; want %q", tc.files, got, tc.want)
				}
			})
		}
	})
	t.Run("check", func(t *testing.T) {
		code := []string{"code/spec/spec.go", "code/cmd/god/main.go"}
		withContract := append([]string{"contract/tests.txt"}, code...)
		tests := []struct {
			name    string
			msg     string
			files   []string
			amended []string
			want    string
		}{
			{name: "amend keeps areas of the amended commit", msg: "spec: reject misplaced guards\n", files: []string{"code/cmd/god/main.go"}, amended: []string{"code/spec/spec.go"}},
			{name: "reword with contract trailer", msg: "spec: mark slow groups\n\nContract: groups skipped under -short are marked\n", files: withContract, amended: withContract},
			{name: "title only", msg: "spec: reject misplaced guards\n", files: code},
			{name: "two areas", msg: "spec, cmd/god: share flag parsing\n", files: code},
			{name: "all", msg: "all: rename module\n", files: code},
			{name: "body and trailer", msg: "spec: reject misplaced guards\n\nExplains why.\n\nCo-Authored-By: A Person <a@example.com>\n", files: code},
			{name: "git comments ignored", msg: "spec: reject misplaced guards\n# Please enter the commit message\n", files: code},
			{name: "contract trailer", msg: "spec: mark slow groups\n\nContract: groups skipped under -short are marked\n", files: withContract},
			{name: "fixup", msg: "fixup! anything goes\n", files: code},
			{name: "revert", msg: "Revert \"spec: x\"\n", files: code},
			{name: "empty", msg: "# only comments\n", files: code, want: "empty commit message"},
			{name: "no area", msg: "reject misplaced guards\n", files: code, want: "must start with \"area: \""},
			{name: "unchanged area", msg: "errs: reject misplaced guards\n", files: code, want: "area \"errs\" is not changed"},
			{name: "uppercase", msg: "spec: Reject misplaced guards\n", files: code, want: "lowercase"},
			{name: "period", msg: "spec: reject misplaced guards.\n", files: code, want: "period"},
			{name: "long title", msg: "spec: " + strings.Repeat("x", 70) + "\n", files: code, want: "title is 76 characters"},
			{name: "no blank line", msg: "spec: reject guards\nbody\n", files: code, want: "second line must be blank"},
			{name: "long body line", msg: "spec: reject guards\n\n" + strings.Repeat("word ", 20) + "\n", files: code, want: "wrap at 72"},
			{name: "long url allowed", msg: "spec: reject guards\n\nhttps://example.com/" + strings.Repeat("x", 80) + "\n", files: code},
			{name: "missing contract trailer", msg: "spec: mark slow groups\n", files: withContract, want: "Contract: why"},
			{name: "empty contract trailer", msg: "spec: mark slow groups\n\nContract:\n", files: withContract, want: "Contract: why"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				err := checkMessage(tc.msg, tc.files, tc.amended...)
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("checkMessage = %v; want %q", err, tc.want)
				}
			})
		}
	})
}
