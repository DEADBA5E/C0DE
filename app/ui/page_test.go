package ui

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DEADBA5E/C0DE/app/tasks"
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

	t.Run("routes", func(t *testing.T) {
		tests := []struct {
			name string
			path string
			want string
		}{
			{name: "todo page", path: "/", want: "<title>Tasks</title>"},
			{name: "task list", path: "/tasks", want: `"items":[{`},
			{name: "API docs", path: "/docs", want: "<html"},
			{name: "OpenAPI spec", path: "/openapi.yaml", want: "openapi:"},
		}
		server, _ := newServer(t, "buy milk")
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resp, err := http.Get(server.URL + tc.path)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				body, err := io.ReadAll(resp.Body)
				switch {
				case err != nil:
					t.Fatal(err)
				case resp.StatusCode != http.StatusOK:
					t.Fatalf("GET %s = %d; want 200", tc.path, resp.StatusCode)
				case !strings.Contains(string(body), tc.want):
					t.Fatalf("GET %s is missing %q", tc.path, tc.want)
				}
			})
		}
	})
}
