package api

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"dead/db"
	"github.com/cockroachdb/errors"
	"github.com/danielgtaylor/huma/v2"
)

type Task struct {
	CreatedAt time.Time `json:"created_at"`
	Done      bool      `json:"done"`
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateTaskIn struct {
	Title string `json:"title" maxLength:"200" minLength:"1"`
}

type UpdateTaskIn struct {
	Done  *bool   `json:"done,omitempty"`
	Title *string `json:"title,omitempty" maxLength:"200" minLength:"1"`
}

type createTaskRequest struct {
	Body CreateTaskIn
}

type updateTaskRequest struct {
	Body UpdateTaskIn
	ID   int64 `path:"id"`
}

type taskRequest struct {
	ID int64 `path:"id"`
}

type taskResponse struct {
	Body Task
}

type tasksResponse struct {
	Body []Task
}

type tasks struct {
	queries *db.Queries
}

func registerTasks(api huma.API, t tasks) {
	huma.Register(api, huma.Operation{DefaultStatus: http.StatusCreated, Method: http.MethodPost, OperationID: "create-task", Path: "/tasks", Summary: "Create a task", Tags: []string{"tasks"}}, t.create)
	huma.Register(api, huma.Operation{Method: http.MethodGet, OperationID: "list-tasks", Path: "/tasks", Summary: "List tasks", Tags: []string{"tasks"}}, t.list)
	huma.Register(api, huma.Operation{Method: http.MethodGet, OperationID: "get-task", Path: "/tasks/{id}", Summary: "Get a task", Tags: []string{"tasks"}}, t.get)
	huma.Register(api, huma.Operation{Method: http.MethodPatch, OperationID: "update-task", Path: "/tasks/{id}", Summary: "Update a task", Tags: []string{"tasks"}}, t.update)
	huma.Register(api, huma.Operation{DefaultStatus: http.StatusNoContent, Method: http.MethodDelete, OperationID: "delete-task", Path: "/tasks/{id}", Summary: "Delete a task", Tags: []string{"tasks"}}, t.delete)
}

func (t tasks) create(ctx context.Context, in *createTaskRequest) (*taskResponse, error) {
	now := db.Now()
	task, err := t.queries.CreateTask(ctx, db.CreateTaskParams{CreatedAt: now, Title: in.Body.Title, UpdatedAt: now})
	return found(task, err)
}

func (t tasks) list(ctx context.Context, _ *struct{}) (*tasksResponse, error) {
	rows, err := t.queries.ListTasks(ctx)
	if err != nil {
		return nil, err
	}
	out := &tasksResponse{Body: make([]Task, 0, len(rows))}
	for _, row := range rows {
		out.Body = append(out.Body, newTask(row))
	}
	return out, nil
}

func (t tasks) get(ctx context.Context, in *taskRequest) (*taskResponse, error) {
	return found(t.queries.GetTask(ctx, in.ID))
}

func (t tasks) update(ctx context.Context, in *updateTaskRequest) (*taskResponse, error) {
	params := db.UpdateTaskParams{ID: in.ID, UpdatedAt: db.Now()}
	if in.Body.Title != nil {
		params.Title = sql.NullString{String: *in.Body.Title, Valid: true}
	}
	if in.Body.Done != nil {
		params.Done = sql.NullBool{Bool: *in.Body.Done, Valid: true}
	}
	return found(t.queries.UpdateTask(ctx, params))
}

func (t tasks) delete(ctx context.Context, in *taskRequest) (*struct{}, error) {
	n, err := t.queries.DeleteTask(ctx, in.ID)
	switch {
	case err != nil:
		return nil, err
	case n == 0:
		return nil, huma.Error404NotFound("task not found")
	}
	return nil, nil
}

func found(task db.Task, err error) (*taskResponse, error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, huma.Error404NotFound("task not found")
	case err != nil:
		return nil, err
	}
	return &taskResponse{Body: newTask(task)}, nil
}

func newTask(task db.Task) Task {
	return Task{CreatedAt: task.CreatedAt.Time, Done: task.Done, ID: task.ID, Title: task.Title, UpdatedAt: task.UpdatedAt.Time}
}
