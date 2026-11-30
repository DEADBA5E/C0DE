package ui

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"dead/tasks"
)

func TestPage(t *testing.T) {
	t.Run("render", func(t *testing.T) {
		done := true
		tests := []struct {
			done    bool
			name    string
			titles  []string
			want    []string
			wantNot []string
		}{
			{name: "empty", want: []string{"<title>Tasks</title>", `name="title"`, `maxlength="200"`, "Nothing to do."}},
			{name: "tasks", titles: []string{"buy milk", "walk dog"}, want: []string{"buy milk", "walk dog", `aria-label="Delete"`}, wantNot: []string{"Nothing to do.", `class="done"`}},
			{done: true, name: "done task", titles: []string{"buy milk"}, want: []string{`class="done"`, "✓"}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				server, service := newServer(t, tc.titles...)
				if tc.done {
					if _, err := service.Update(t.Context(), 1, tasks.UpdateTaskIn{Done: &done}); err != nil {
						t.Fatal(err)
					}
				}
				resp, err := http.Get(server.URL)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				body, err := io.ReadAll(resp.Body)
				if err != nil {
					t.Fatal(err)
				}
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("GET / = %d; want 200", resp.StatusCode)
				}
				for _, want := range tc.want {
					if !strings.Contains(string(body), want) {
						t.Errorf("page is missing %q", want)
					}
				}
				for _, unwanted := range tc.wantNot {
					if strings.Contains(string(body), unwanted) {
						t.Errorf("page has %q", unwanted)
					}
				}
			})
		}
	})
}
