package db_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/DEADBA5E/C0DE/app/db"
)

func TestConnect(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		tests := []struct {
			dsn     string
			journal string
			name    string
		}{
			{dsn: ":memory:", journal: "memory", name: "memory"},
			{dsn: filepath.Join(t.TempDir(), "file.db"), journal: "wal", name: "file"},
			{dsn: "file:" + filepath.Join(t.TempDir(), "query.db") + "?mode=rwc", journal: "wal", name: "with query"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				conn, err := db.Connect(tc.dsn)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { conn.Close() })
				var timeout, foreignKeys int
				var journal string
				for pragma, dest := range map[string]any{"busy_timeout": &timeout, "foreign_keys": &foreignKeys, "journal_mode": &journal} {
					if err := conn.QueryRow("PRAGMA " + pragma).Scan(dest); err != nil {
						t.Fatal(err)
					}
				}
				switch {
				case foreignKeys != 1:
					t.Fatalf("foreign_keys = %d; want 1", foreignKeys)
				case journal != tc.journal:
					t.Fatalf("journal_mode = %q; want %q", journal, tc.journal)
				case timeout != 5000:
					t.Fatalf("busy_timeout = %d; want 5000", timeout)
				case conn.Stats().MaxOpenConnections != 1:
					t.Fatalf("max open connections = %d; want 1", conn.Stats().MaxOpenConnections)
				}
			})
		}
	})
}

func TestOpen(t *testing.T) {
	t.Run("migrations", func(t *testing.T) {
		tests := []struct {
			legacy bool
			name   string
			opens  int
		}{
			{name: "new database", opens: 1},
			{name: "reopened database", opens: 2},
			{legacy: true, name: "database from before migrations", opens: 1},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				ctx := context.Background()
				dsn := filepath.Join(t.TempDir(), "tasks.db")
				if tc.legacy {
					conn, err := db.Connect(dsn)
					if err != nil {
						t.Fatal(err)
					}
					_, err = conn.ExecContext(ctx, "CREATE TABLE tasks (created_at DATETIME NOT NULL, done BOOLEAN NOT NULL DEFAULT FALSE, id INTEGER PRIMARY KEY, title TEXT NOT NULL, updated_at DATETIME NOT NULL); INSERT INTO tasks (created_at, title, updated_at) VALUES ('2026-01-01T00:00:00.000Z', 'kept', '2026-01-01T00:00:00.000Z')")
					conn.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
				for range tc.opens {
					conn, err := db.Open(ctx, dsn)
					if err != nil {
						t.Fatal(err)
					}
					var version int
					err = conn.QueryRowContext(ctx, "SELECT max(version_id) FROM goose_db_version").Scan(&version)
					conn.Close()
					switch {
					case err != nil:
						t.Fatal(err)
					case version != 1:
						t.Fatalf("schema version = %d; want 1", version)
					}
				}
			})
		}
	})
}
