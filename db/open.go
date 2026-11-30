package db

import (
	"context"
	"database/sql"
	_ "embed"
	"strings"

	"github.com/cockroachdb/errors"
	_ "modernc.org/sqlite"
)

//go:generate sqlc generate

//go:embed schema.sql
var Schema string

func Connect(dsn string) (*sql.DB, error) {
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	conn, err := sql.Open("sqlite", dsn+sep+"_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, errors.Wrap(err, "db: open")
	}
	conn.SetMaxOpenConns(1)
	return conn, nil
}

func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	conn, err := Connect(dsn)
	if err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, Schema); err != nil {
		conn.Close()
		return nil, errors.Wrap(err, "db: apply schema")
	}
	return conn, nil
}

func Dump(ctx context.Context) ([]byte, error) {
	conn, err := Open(ctx, ":memory:")
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, "SELECT sql FROM sqlite_schema WHERE sql IS NOT NULL ORDER BY type, name")
	if err != nil {
		return nil, errors.Wrap(err, "db: dump schema")
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var stmt string
		if err := rows.Scan(&stmt); err != nil {
			return nil, errors.Wrap(err, "db: dump schema")
		}
		b.WriteString(stmt + ";\n")
	}
	return []byte(b.String()), errors.Wrap(rows.Err(), "db: dump schema")
}
