package db_test

import (
	"path/filepath"
	"testing"

	"dead/db"
)

func TestConnect(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		tests := []struct {
			dsn  string
			name string
		}{
			{dsn: ":memory:", name: "memory"},
			{dsn: filepath.Join(t.TempDir(), "file.db"), name: "file"},
			{dsn: "file:" + filepath.Join(t.TempDir(), "query.db") + "?mode=rwc", name: "with query"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				conn, err := db.Connect(tc.dsn)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { conn.Close() })
				var timeout int
				if err := conn.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil {
					t.Fatal(err)
				}
				switch {
				case timeout != 5000:
					t.Fatalf("busy_timeout = %d; want 5000", timeout)
				case conn.Stats().MaxOpenConnections != 1:
					t.Fatalf("max open connections = %d; want 1", conn.Stats().MaxOpenConnections)
				}
			})
		}
	})
}
