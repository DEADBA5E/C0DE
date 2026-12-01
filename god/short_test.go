package god

import (
	"reflect"
	"strings"
	"testing"
)

func TestShort(t *testing.T) {
	t.Run("flags", func(t *testing.T) {
		tests := []struct {
			args []string
			name string
			want bool
		}{
			{args: []string{"-v", "./code/..."}, name: "absent"},
			{args: []string{"-short"}, name: "single dash", want: true},
			{args: []string{"--short"}, name: "double dash", want: true},
			{args: []string{"-short=true"}, name: "explicit true", want: true},
			{args: []string{"-short=false"}, name: "explicit false"},
			{args: []string{"-run", "short"}, name: "flag value"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if got := hasFlag(tc.args, "short"); got != tc.want {
					t.Fatalf("hasFlag(%q) = %v; want %v", tc.args, got, tc.want)
				}
			})
		}
	})
	t.Run("report", func(t *testing.T) {
		tests := []struct {
			config   string
			events   string
			name     string
			verbose  bool
			want     string
			wantSlow []string
		}{
			{events: `{"Action":"output","Package":"p","Test":"TestA","Output":"=== RUN   TestA\n"}
{"Action":"pass","Package":"p","Test":"TestA","Elapsed":0.01}
{"Action":"output","Package":"p","Output":"PASS\n"}
{"Action":"output","Package":"p","Output":"ok  \tp\t0.1s\n"}
{"Action":"pass","Package":"p","Elapsed":0.1}`, name: "fast", want: "ok  \tp\t0.1s\n"},
			{events: `{"Action":"output","Package":"p","Test":"TestA","Output":"=== RUN   TestA\n"}
{"Action":"pass","Package":"p","Test":"TestA","Elapsed":0.01}`, name: "verbose", verbose: true, want: "=== RUN   TestA\n"},
			{events: `{"Action":"output","Package":"p","Test":"TestA","Output":"--- FAIL: TestA\n"}
{"Action":"fail","Package":"p","Test":"TestA","Elapsed":0.01}`, name: "failure output", want: "--- FAIL: TestA\n"},
			{events: `{"Action":"pass","Package":"p","Test":"TestA","Elapsed":1.25}`, name: "slow test", wantSlow: []string{"p TestA 1.25s"}},
			{events: `{"Action":"pass","Package":"p","Test":"TestA/group","Elapsed":1.25}`, name: "slow subtest counts toward its test"},
			{events: `{"Action":"pass","Package":"p","Elapsed":10.5}`, name: "slow package", wantSlow: []string{"p 10.50s"}},
			{config: `{"test": {"budget": "2s"}}`, events: `{"Action":"pass","Package":"p","Test":"TestA","Elapsed":1.25}`, name: "raised budget"},
			{config: `{"test": {"budget": "0", "packageBudget": "0"}}`, events: `{"Action":"pass","Package":"p","Test":"TestA","Elapsed":9}
{"Action":"pass","Package":"p","Elapsed":9}`, name: "budget off"},
			{events: `{"Action":"output","Package":"p","Test":"TestA","Output":"skip\n"}
{"Action":"skip","Package":"p","Test":"TestA","Elapsed":5}`, name: "skipped"},
			{events: `{"Action":"output","Package":"p","Test":"TestA","Output":"panic: boom\n"}
{"Action":"output","Package":"p","Output":"FAIL\tp\t0.1s\n"}
{"Action":"fail","Package":"p","Elapsed":0.1}`, name: "crashed test output", want: "panic: boom\nFAIL\tp\t0.1s\n"},
			{events: `{"Action":"output","Package":"p","Test":"TestA","Output":"timeout\n"}`, name: "unfinished at end of stream", want: "timeout\n"},
			{events: `{"Action":"build-output","Output":"# p\n"}`, name: "build output", want: "# p\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				cfg, err := parseConfig([]byte(tc.config))
				if err != nil {
					t.Fatal(err)
				}
				var out strings.Builder
				slow, err := report(strings.NewReader(tc.events), &out, tc.verbose, cfg.Test)
				if err != nil {
					t.Fatal(err)
				}
				if out.String() != tc.want {
					t.Fatalf("output = %q; want %q", out.String(), tc.want)
				}
				if !reflect.DeepEqual(slow, tc.wantSlow) {
					t.Fatalf("slow = %q; want %q", slow, tc.wantSlow)
				}
			})
		}
	})
}
