CREATE TABLE tasks (
  /* old_at TEXT, */
  created_at DATETIME NOT NULL,
  done_at DATETIME,
  id INTEGER PRIMARY KEY,
  note TEXT NOT NULL DEFAULT '-- not a comment, (really)',
  title TEXT NOT NULL, -- zz TEXT,
  UNIQUE (title, created_at)
);

ALTER TABLE tasks ADD COLUMN archived_at DATETIME;
