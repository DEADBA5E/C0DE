-- created_at TEXT in a comment is ignored
CREATE TABLE IF NOT EXISTS events (
  created_at DATETIME NOT NULL,
  deleted_at datetime,
  ends DATETIME,
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL DEFAULT 'a, b (c)',
  Seen_AT DATETIME,
  starts TIMESTAMP,
  updated_at TEXT NOT NULL,
  UNIQUE (name, created_at)
);

CREATE TABLE people (
  name TEXT NOT NULL,
  id INTEGER PRIMARY KEY,
  age INTEGER
);

ALTER TABLE events ADD COLUMN archived_at INTEGER;
ALTER TABLE events ADD reviewed_at DATETIME;
