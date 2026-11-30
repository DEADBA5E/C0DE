package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/DEADBA5E/C0DE/app/api"
	"github.com/DEADBA5E/C0DE/app/db"
	"github.com/DEADBA5E/C0DE/app/tasks"
	"github.com/danielgtaylor/huma/v2/humatest"
)

func newAPI(t *testing.T) humatest.TestAPI {
	conn, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	_, testAPI := humatest.New(t, api.Config())
	api.Register(testAPI, &tasks.Service{Queries: db.New(conn)})
	return testAPI
}

func TestTasks(t *testing.T) {
	t.Run("requests", func(t *testing.T) {
		tests := []struct {
			args   []any
			method string
			name   string
			path   string
			want   int
		}{
			{args: []any{map[string]any{"title": "write tests"}}, method: http.MethodPost, name: "create", path: "/tasks", want: http.StatusCreated},
			{args: []any{map[string]any{"title": ""}}, method: http.MethodPost, name: "create empty title", path: "/tasks", want: http.StatusUnprocessableEntity},
			{args: []any{map[string]any{"title": "   "}}, method: http.MethodPost, name: "create blank title", path: "/tasks", want: http.StatusUnprocessableEntity},
			{method: http.MethodGet, name: "list", path: "/tasks", want: http.StatusOK},
			{method: http.MethodGet, name: "get", path: "/tasks/1", want: http.StatusOK},
			{method: http.MethodGet, name: "get missing", path: "/tasks/99", want: http.StatusNotFound},
			{args: []any{map[string]any{"done": true}}, method: http.MethodPatch, name: "update", path: "/tasks/1", want: http.StatusOK},
			{args: []any{map[string]any{"title": "   "}}, method: http.MethodPatch, name: "update blank title", path: "/tasks/1", want: http.StatusUnprocessableEntity},
			{args: []any{map[string]any{"done": true}}, method: http.MethodPatch, name: "update missing", path: "/tasks/99", want: http.StatusNotFound},
			{method: http.MethodDelete, name: "delete", path: "/tasks/1", want: http.StatusNoContent},
			{method: http.MethodDelete, name: "delete missing", path: "/tasks/1", want: http.StatusNotFound},
		}
		testAPI := newAPI(t)
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resp := testAPI.Do(tc.method, tc.path, tc.args...)
				if resp.Code != tc.want {
					t.Fatalf("%s %s = %d; want %d: %s", tc.method, tc.path, resp.Code, tc.want, resp.Body)
				}
			})
		}
	})

	t.Run("update", func(t *testing.T) {
		tests := []struct {
			body map[string]any
			name string
			want tasks.Task
		}{
			{body: map[string]any{"done": true}, name: "done keeps title", want: tasks.Task{Done: true, ID: 1, Title: "write tests"}},
			{body: map[string]any{"title": "ship it"}, name: "title keeps done", want: tasks.Task{Done: true, ID: 1, Title: "ship it"}},
			{body: map[string]any{}, name: "empty keeps both", want: tasks.Task{Done: true, ID: 1, Title: "ship it"}},
			{body: map[string]any{"done": false, "title": "again"}, name: "both", want: tasks.Task{ID: 1, Title: "again"}},
		}
		testAPI := newAPI(t)
		testAPI.Post("/tasks", map[string]any{"title": "write tests"})
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resp := testAPI.Patch("/tasks/1", tc.body)
				if resp.Code != http.StatusOK {
					t.Fatalf("PATCH /tasks/1 = %d: %s", resp.Code, resp.Body)
				}
				var got tasks.Task
				if err := json.Unmarshal(resp.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if got.CreatedAt.IsZero() || got.UpdatedAt.Before(got.CreatedAt) {
					t.Fatalf("times = %v, %v; want created_at set and updated_at after it", got.CreatedAt, got.UpdatedAt)
				}
				got.CreatedAt, got.UpdatedAt = tc.want.CreatedAt, tc.want.UpdatedAt
				if got != tc.want {
					t.Fatalf("task = %+v; want %+v", got, tc.want)
				}
				if fetched := testAPI.Get("/tasks/1"); fetched.Body.String() != resp.Body.String() {
					t.Fatalf("GET /tasks/1 = %s; want %s", fetched.Body, resp.Body)
				}
			})
		}
	})

	t.Run("pages", func(t *testing.T) {
		tests := []struct {
			name     string
			path     string
			want     int
			wantIDs  []int64
			wantNext *int64
		}{
			{name: "first page", path: "/tasks?limit=2", want: http.StatusOK, wantIDs: []int64{1, 2}, wantNext: ptr(int64(2))},
			{name: "middle page", path: "/tasks?after=2&limit=2", want: http.StatusOK, wantIDs: []int64{3, 4}, wantNext: ptr(int64(4))},
			{name: "last page", path: "/tasks?after=4&limit=2", want: http.StatusOK, wantIDs: []int64{5}},
			{name: "past the end", path: "/tasks?after=5", want: http.StatusOK, wantIDs: []int64{}},
			{name: "default limit", path: "/tasks", want: http.StatusOK, wantIDs: []int64{1, 2, 3, 4, 5}},
			{name: "zero limit", path: "/tasks?limit=0", want: http.StatusUnprocessableEntity},
			{name: "max limit", path: fmt.Sprintf("/tasks?limit=%d", tasks.MaxPage), want: http.StatusOK, wantIDs: []int64{1, 2, 3, 4, 5}},
			{name: "limit over max", path: fmt.Sprintf("/tasks?limit=%d", tasks.MaxPage+1), want: http.StatusUnprocessableEntity},
		}
		testAPI := newAPI(t)
		for _, title := range []string{"a", "b", "c", "d", "e"} {
			testAPI.Post("/tasks", map[string]any{"title": title})
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resp := testAPI.Get(tc.path)
				if resp.Code != tc.want {
					t.Fatalf("GET %s = %d; want %d: %s", tc.path, resp.Code, tc.want, resp.Body)
				}
				if tc.want != http.StatusOK {
					return
				}
				var page tasks.TaskPage
				if err := json.Unmarshal(resp.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				ids := []int64{}
				for _, task := range page.Items {
					ids = append(ids, task.ID)
				}
				switch {
				case !slices.Equal(ids, tc.wantIDs):
					t.Fatalf("ids = %v; want %v", ids, tc.wantIDs)
				case (page.Next == nil) != (tc.wantNext == nil) || page.Next != nil && *page.Next != *tc.wantNext:
					t.Fatalf("next = %v; want %v", page.Next, tc.wantNext)
				}
			})
		}
	})
}

func ptr[T any](v T) *T { return &v }
