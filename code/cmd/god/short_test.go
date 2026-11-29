package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestShort(t *testing.T) {
	t.Run("flags", func(t *testing.T) {
		tests := []struct {
			name string
			args []string
			want bool
		}{
			{name: "absent", args: []string{"-v", "./code/..."}},
			{name: "single dash", args: []string{"-short"}, want: true},
			{name: "double dash", args: []string{"--short"}, want: true},
			{name: "explicit true", args: []string{"-short=true"}, want: true},
			{name: "explicit false", args: []string{"-short=false"}},
			{name: "flag value", args: []string{"-run", "short"}},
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
			name     string
			events   string
			verbose  bool
			want     string
			wantSlow []string
		}{
			{name: "fast", events: `{"Action":"output","Package":"p","Test":"TestA","Output":"=== RUN   TestA\n"}
{"Action":"pass","Package":"p","Test":"TestA","Elapsed":0.01}
{"Action":"output","Package":"p","Output":"PASS\n"}
{"Action":"output","Package":"p","Output":"ok  \tp\t0.1s\n"}
{"Action":"pass","Package":"p","Elapsed":0.1}`, want: "ok  \tp\t0.1s\n"},
			{name: "verbose", verbose: true, events: `{"Action":"output","Package":"p","Test":"TestA","Output":"=== RUN   TestA\n"}
{"Action":"pass","Package":"p","Test":"TestA","Elapsed":0.01}`, want: "=== RUN   TestA\n"},
			{name: "failure output", events: `{"Action":"output","Package":"p","Test":"TestA","Output":"--- FAIL: TestA\n"}
{"Action":"fail","Package":"p","Test":"TestA","Elapsed":0.01}`, want: "--- FAIL: TestA\n"},
			{name: "slow test", events: `{"Action":"pass","Package":"p","Test":"TestA","Elapsed":0.25}`, wantSlow: []string{"p TestA 0.25s"}},
			{name: "slow subtest counts toward its test", events: `{"Action":"pass","Package":"p","Test":"TestA/group","Elapsed":0.25}`},
			{name: "slow package", events: `{"Action":"pass","Package":"p","Elapsed":2.5}`, wantSlow: []string{"p 2.50s"}},
			{name: "skipped", events: `{"Action":"output","Package":"p","Test":"TestA","Output":"skip\n"}
{"Action":"skip","Package":"p","Test":"TestA","Elapsed":5}`},
			{name: "build output", events: `{"Action":"build-output","Output":"# p\n"}`, want: "# p\n"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				var out strings.Builder
				slow, err := report(strings.NewReader(tc.events), &out, tc.verbose)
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
