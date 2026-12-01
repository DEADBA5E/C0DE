package god

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestCommitMessage(t *testing.T) {
	saved := modules
	t.Cleanup(func() { modules = saved })
	modules = []string{".", "code", "tools/lint"}
	t.Run("areas", func(t *testing.T) {
		tests := []struct {
			files []string
			name  string
			want  []string
		}{
			{files: []string{"code/spec/spec.go"}, name: "package", want: []string{"spec"}},
			{files: []string{"code/cmd/god/main.go", "code/cmd/god/hooks.go"}, name: "nested package", want: []string{"cmd/god"}},
			{files: []string{"code/spec/testdata/src/shape/shape_test.go"}, name: "testdata belongs to its package", want: []string{"spec"}},
			{files: []string{"code/go.mod"}, name: "module root", want: []string{"code"}},
			{files: []string{"doc/review.md", "contract/tests.txt"}, name: "top-level directory", want: []string{"contract", "doc"}},
			{files: []string{"README.md"}, name: "root file", want: []string{"all"}},
			{files: []string{"tools/lint/rules/rules.go"}, name: "deeper module", want: []string{"rules"}},
			{files: []string{"tools/main.go"}, name: "outside nested modules", want: []string{"tools"}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := areas(tc.files); !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("areas(%q) = %q; want %q", tc.files, got, tc.want)
				}
			})
		}
	})
	t.Run("amend detection", func(t *testing.T) {
		tests := []struct {
			args   []string
			name   string
			sha    string
			source string
			want   bool
		}{
			{args: []string{"git", "commit", "--amend", "--no-edit"}, name: "amend", sha: "HEAD", source: "commit", want: true},
			{args: []string{"git", "commit", "--amend", "-m", "reworded"}, name: "amend with message", source: "message", want: true},
			{args: []string{"git", "commit", "--amend", "-F", "msg.txt"}, name: "amend with file", source: "message", want: true},
			{args: []string{"git", "commit", "--amen", "--no-edit"}, name: "abbreviated amend", sha: "HEAD", source: "commit", want: true},
			{args: []string{"git", "commit", "-C", "HEAD"}, name: "reuse message", sha: "HEAD", source: "commit"},
			{args: []string{"git", "commit", "-c", "HEAD"}, name: "edit reused message", sha: "HEAD", source: "commit"},
			{args: []string{"git", "commit", "-m", "new"}, name: "new commit", source: "message"},
			{args: []string{"git", "commit", "-m", "handle --amend"}, name: "amend inside a message", source: "message"},
			{args: []string{"git", "commit", "-am", "--amend"}, name: "message after combined flags", source: "message"},
			{args: []string{"git", "commit", "--message", "--amend"}, name: "long message flag", source: "message"},
			{args: []string{"git", "commit", "--message=--amend"}, name: "inline long message", source: "message"},
			{args: []string{"git", "commit", "--mess", "--amend"}, name: "abbreviated message flag", source: "message"},
			{args: []string{"git", "commit", "-mfix", "--amend"}, name: "attached message then amend", source: "message", want: true},
			{name: "unknown parent amend", sha: "HEAD", source: "commit", want: true},
			{name: "unknown parent message", source: "message"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := markAmend(tc.source, tc.sha, tc.args); got != tc.want {
					t.Fatalf("markAmend(%q, %q, %q) = %v; want %v", tc.source, tc.sha, tc.args, got, tc.want)
				}
			})
		}
	})
	t.Run("parent arguments", func(t *testing.T) {
		tests := []struct {
			name string
			pid  int
			want bool
		}{
			{name: "this process", pid: os.Getpid(), want: true},
			{name: "no such process", pid: 1 << 30},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				args := processArgs(tc.pid)
				if got := len(args) > 0 && strings.HasSuffix(args[0], os.Args[0][strings.LastIndex(os.Args[0], "/")+1:]); got != tc.want {
					t.Fatalf("processArgs(%d) = %q; want own args %v", tc.pid, args, tc.want)
				}
			})
		}
	})
	t.Run("check", func(t *testing.T) {
		code := []string{"code/spec/spec.go", "code/cmd/god/main.go"}
		withContract := append([]string{"contract/tests.txt"}, code...)
		withModuleContract := append([]string{"code/contract/api.yaml"}, code...)
		withContractCommand := append([]string{"code/cmd/contract/main.go"}, code...)
		tests := []struct {
			config string
			files  []string
			msg    string
			name   string
			want   string
		}{
			{files: code, msg: "spec: reject misplaced guards\n", name: "title only"},
			{files: code, msg: "spec, cmd/god: share flag parsing\n", name: "two areas"},
			{files: code, msg: "all: rename module\n", name: "all"},
			{files: code, msg: "spec: reject misplaced guards\n\nExplains why.\n\nCo-Authored-By: A Person <a@example.com>\n", name: "body and trailer"},
			{files: code, msg: "spec: reject misplaced guards\n# Please enter the commit message\n", name: "git comments ignored"},
			{files: withContract, msg: "spec: mark slow groups\n", name: "contract change needs no trailer"},
			{files: code, msg: "fixup! anything goes\n", name: "fixup"},
			{files: code, msg: "Revert \"spec: x\"\n", name: "revert"},
			{files: code, msg: "# only comments\n", name: "empty", want: "empty commit message"},
			{files: code, msg: "reject misplaced guards\n", name: "no area", want: "must start with \"area: \""},
			{files: code, msg: "errs: reject misplaced guards\n", name: "unchanged area", want: "area \"errs\" is not changed"},
			{files: code, msg: "spec: Reject misplaced guards\n", name: "uppercase", want: "lowercase"},
			{files: code, msg: "spec: reject misplaced guards.\n", name: "period", want: "period"},
			{files: code, msg: "spec: " + strings.Repeat("x", 70) + "\n", name: "long title", want: "title is 76 characters"},
			{files: code, msg: "spec: reject guards\nbody\n", name: "no blank line", want: "second line must be blank"},
			{files: code, msg: "spec: reject guards\n\n" + strings.Repeat("word ", 20) + "\n", name: "long body line", want: "wrap at 72"},
			{files: code, msg: "spec: reject guards\n\nhttps://example.com/" + strings.Repeat("x", 80) + "\n", name: "long url allowed"},
			{files: withModuleContract, msg: "spec: add an endpoint\n", name: "nested module contract"},
			{config: `{"commits": {"areas": false}}`, files: code, msg: "Fix things.\n", name: "areas off"},
			{config: `{"commits": {"width": 0}}`, files: code, msg: "spec: " + strings.Repeat("x", 100) + "\n", name: "width off"},
			{config: `{"commits": {"style": "start = h1, list+, paragraph?"}}`, files: code, msg: "spec: reject guards\n\n- one\n- two\n\nCo-Authored-By: A Person <a@example.com>\n", name: "style"},
			{config: `{"commits": {"style": "start = h1, list+, paragraph?"}}`, files: code, msg: "spec: reject guards\n\nProse.\n", name: "style mismatch", want: "structure: expected list, got paragraph"},
			{config: `{"commits": {"style": "start = h1, list+"}}`, files: code, msg: "spec: reject guards\n", name: "style missing body", want: "expected list, got end of document"},
			{files: withContractCommand, msg: "cmd/contract, spec: print the schema\n", name: "contract command is not a contract"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				cfg, err := parseConfig([]byte(tc.config))
				if err != nil {
					t.Fatal(err)
				}
				err = checkMessage(tc.msg, tc.files, cfg.Commits)
				if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
					t.Fatalf("checkMessage = %v; want %q", err, tc.want)
				}
			})
		}
	})
}
