package ui

import (
	"context"
	"reflect"
	"strconv"
	"testing"

	"github.com/DEADBA5E/C0DE/app/db"
	"github.com/DEADBA5E/C0DE/app/tasks"
	"github.com/cockroachdb/errors"
	"neui.dev/api"
	"neui.dev/nekit"
)

func TestConfirmDelete(t *testing.T) {
	t.Run("answers", func(t *testing.T) {
		declined := errors.New("dismissed")
		tests := []struct {
			answer    nekit.AskOutput
			askErr    error
			id        int64
			name      string
			wantAsked bool
			wantErr   error
			wantLeft  int
		}{
			{answer: nekit.AskOutput{Picked: []string{"Delete"}}, id: 1, name: "delete", wantAsked: true},
			{answer: nekit.AskOutput{Picked: []string{"Keep"}}, id: 1, name: "keep", wantAsked: true, wantErr: api.ErrCanceledByUser, wantLeft: 1},
			{askErr: declined, id: 1, name: "dismissed", wantAsked: true, wantErr: declined, wantLeft: 1},
			{id: 99, name: "missing", wantErr: tasks.ErrNotFound, wantLeft: 1},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				ctx := context.Background()
				conn, err := db.Open(ctx, ":memory:")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { conn.Close() })
				asked := false
				app := newApp(db.New(conn), func(context.Context, nekit.AskInput) (nekit.AskOutput, error) {
					asked = true
					return tc.answer, tc.askErr
				})
				if _, err := app.tasks.Create(ctx, tasks.CreateTaskIn{Title: "first"}); err != nil {
					t.Fatal(err)
				}
				_, err = app.confirmDelete(ctx, DeleteTaskIn{ID: tc.id})
				left, listErr := app.tasks.List(ctx)
				switch {
				case listErr != nil:
					t.Fatal(listErr)
				case !errors.Is(err, tc.wantErr):
					t.Fatalf("err = %v; want %v", err, tc.wantErr)
				case asked != tc.wantAsked:
					t.Fatalf("asked = %t; want %t", asked, tc.wantAsked)
				case len(left) != tc.wantLeft:
					t.Fatalf("tasks left = %d; want %d", len(left), tc.wantLeft)
				}
			})
		}
	})
}

func TestToolInputs(t *testing.T) {
	t.Run("title limit", func(t *testing.T) {
		tests := []struct {
			in   reflect.Type
			name string
		}{
			{in: reflect.TypeFor[EditTaskIn](), name: "edit task"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				field, _ := tc.in.FieldByName("Title")
				if got := field.Tag.Get("maxLength"); got != strconv.Itoa(tasks.MaxTitle) {
					t.Fatalf("maxLength = %q; want %d", got, tasks.MaxTitle)
				}
			})
		}
	})
}
