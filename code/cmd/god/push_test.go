package main

import (
	"reflect"
	"testing"
)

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
