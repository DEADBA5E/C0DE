package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/DEADBA5E/C0DE/app/db"
)

func TestTime(t *testing.T) {
	t.Run("storage", func(t *testing.T) {
		tests := []struct {
			in   time.Time
			name string
			want string
		}{
			{in: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC), name: "whole seconds", want: "2026-11-29T12:00:00.000Z"},
			{in: time.Date(2026, 11, 29, 12, 0, 0, 123456789, time.UTC), name: "truncates to milliseconds", want: "2026-11-29T12:00:00.123Z"},
			{in: time.Date(2026, 11, 29, 4, 0, 0, 0, time.FixedZone("PST", -8*60*60)), name: "converts to UTC", want: "2026-11-29T12:00:00.000Z"},
		}
		ctx := context.Background()
		conn, err := db.Open(ctx, ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		queries := db.New(conn)
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				task, err := queries.CreateTask(ctx, db.CreateTaskParams{CreatedAt: db.NewTime(tc.in), Title: tc.name, UpdatedAt: db.NewTime(tc.in)})
				if err != nil {
					t.Fatal(err)
				}
				var stored string
				if err := conn.QueryRowContext(ctx, "SELECT CAST(created_at AS TEXT) FROM tasks WHERE id = ?", task.ID).Scan(&stored); err != nil {
					t.Fatal(err)
				}
				if stored != tc.want {
					t.Fatalf("stored created_at = %q; want %q", stored, tc.want)
				}
				if got := task.CreatedAt.Format(db.TimeFormat); got != tc.want {
					t.Fatalf("scanned created_at = %q; want %q", got, tc.want)
				}
			})
		}
	})
}
