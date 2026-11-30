package main

import "testing"

func TestColorFlag(t *testing.T) {
	t.Run("outputs", func(t *testing.T) {
		tests := []struct {
			name     string
			noColor  string
			terminal bool
			want     string
		}{
			{name: "pipe", want: "--no-color"},
			{name: "terminal", terminal: true, want: "--color=always"},
			{name: "terminal with NO_COLOR", noColor: "1", terminal: true, want: "--no-color"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Setenv("NO_COLOR", tc.noColor)
				if got := colorFlag(tc.terminal); got != tc.want {
					t.Fatalf("colorFlag(%t) = %q; want %q", tc.terminal, got, tc.want)
				}
			})
		}
	})
}
