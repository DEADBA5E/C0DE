-- +goose Up
CREATE TABLE IF NOT EXISTS tasks (
  created_at DATETIME NOT NULL,
  done BOOLEAN NOT NULL DEFAULT FALSE,
  id INTEGER PRIMARY KEY,
  title TEXT NOT NULL,
  updated_at DATETIME NOT NULL
);

-- +goose Down
DROP TABLE tasks;
