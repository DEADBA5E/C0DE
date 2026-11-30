-- name: CreateTask :one
INSERT INTO tasks (title, created_at, updated_at)
VALUES (?, ?, ?)
RETURNING *;

-- name: GetTask :one
SELECT * FROM tasks
WHERE id = ?;

-- name: ListTasks :many
SELECT * FROM tasks
ORDER BY id;

-- name: ListTasksAfter :many
SELECT * FROM tasks
WHERE id > ?
ORDER BY id
LIMIT ?;

-- name: UpdateTask :one
UPDATE tasks
SET
  title = coalesce(sqlc.narg('title'), title),
  done = coalesce(sqlc.narg('done'), done),
  updated_at = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: DeleteTask :execrows
DELETE FROM tasks
WHERE id = ?;
