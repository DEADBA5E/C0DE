package tasks_test

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/DEADBA5E/C0DE/app/db"
	"github.com/DEADBA5E/C0DE/app/tasks"
	"github.com/cockroachdb/errors"
)

func newService(t *testing.T) (*tasks.Service, *int) {
	conn, err := db.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	changes := 0
	return &tasks.Service{OnChange: func(context.Context) { changes++ }, Queries: db.New(conn)}, &changes
}

func TestService(t *testing.T) {
	t.Run("operations", func(t *testing.T) {
		done, title, blank := true, "renamed", " "
		tests := []struct {
			name        string
			run         func(ctx context.Context, s *tasks.Service) (tasks.Task, error)
			wantChanges int
			wantErr     error
			wantTitle   string
		}{
			{name: "create", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Create(ctx, tasks.CreateTaskIn{Title: "write tests"})
			}, wantChanges: 1, wantTitle: "write tests"},
			{name: "create empty title", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Create(ctx, tasks.CreateTaskIn{Title: blank})
			}, wantErr: tasks.ErrInvalidTitle},
			{name: "create long title", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Create(ctx, tasks.CreateTaskIn{Title: strings.Repeat("a", tasks.MaxTitle+1)})
			}, wantErr: tasks.ErrInvalidTitle},
			{name: "create longest title", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Create(ctx, tasks.CreateTaskIn{Title: strings.Repeat("é", tasks.MaxTitle)})
			}, wantChanges: 1, wantTitle: strings.Repeat("é", tasks.MaxTitle)},
			{name: "get", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Get(ctx, 1)
			}, wantTitle: "first"},
			{name: "get missing", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Get(ctx, 99)
			}, wantErr: tasks.ErrNotFound},
			{name: "update", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Update(ctx, 1, tasks.UpdateTaskIn{Done: &done, Title: &title})
			}, wantChanges: 1, wantTitle: "renamed"},
			{name: "update empty title", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Update(ctx, 1, tasks.UpdateTaskIn{Title: &blank})
			}, wantErr: tasks.ErrInvalidTitle},
			{name: "update missing", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Update(ctx, 99, tasks.UpdateTaskIn{Done: &done})
			}, wantErr: tasks.ErrNotFound},
			{name: "delete", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Delete(ctx, 1)
			}, wantChanges: 1, wantTitle: "first"},
			{name: "delete missing", run: func(ctx context.Context, s *tasks.Service) (tasks.Task, error) {
				return s.Delete(ctx, 99)
			}, wantErr: tasks.ErrNotFound},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				ctx := context.Background()
				s, changes := newService(t)
				if _, err := s.Create(ctx, tasks.CreateTaskIn{Title: "first"}); err != nil {
					t.Fatal(err)
				}
				*changes = 0
				got, err := tc.run(ctx, s)
				switch {
				case !errors.Is(err, tc.wantErr):
					t.Fatalf("err = %v; want %v", err, tc.wantErr)
				case got.Title != tc.wantTitle:
					t.Fatalf("title = %q; want %q", got.Title, tc.wantTitle)
				case *changes != tc.wantChanges:
					t.Fatalf("changes = %d; want %d", *changes, tc.wantChanges)
				}
			})
		}
	})
}

func TestPage(t *testing.T) {
	t.Run("limits", func(t *testing.T) {
		tests := []struct {
			limit     int
			name      string
			wantErr   error
			wantItems int
		}{
			{limit: 0, name: "zero", wantErr: tasks.ErrInvalidLimit},
			{limit: tasks.MaxPage + 1, name: "over max", wantErr: tasks.ErrInvalidLimit},
			{limit: 1, name: "one", wantItems: 1},
			{limit: tasks.MaxPage, name: "max", wantItems: 2},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				ctx := context.Background()
				s, _ := newService(t)
				for _, title := range []string{"first", "second"} {
					if _, err := s.Create(ctx, tasks.CreateTaskIn{Title: title}); err != nil {
						t.Fatal(err)
					}
				}
				page, err := s.Page(ctx, 0, tc.limit)
				switch {
				case !errors.Is(err, tc.wantErr):
					t.Fatalf("err = %v; want %v", err, tc.wantErr)
				case len(page.Items) != tc.wantItems:
					t.Fatalf("items = %d; want %d", len(page.Items), tc.wantItems)
				}
			})
		}
	})
}

func TestTitleLimit(t *testing.T) {
	t.Run("schema tags", func(t *testing.T) {
		tests := []struct {
			in   any
			name string
		}{
			{in: tasks.CreateTaskIn{}, name: "create"},
			{in: tasks.UpdateTaskIn{}, name: "update"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				field, _ := reflect.TypeOf(tc.in).FieldByName("Title")
				if got := field.Tag.Get("maxLength"); got != strconv.Itoa(tasks.MaxTitle) {
					t.Fatalf("maxLength = %q; want %d", got, tasks.MaxTitle)
				}
			})
		}
	})
}
