package api

import (
	"context"
	"net/http"

	"github.com/DEADBA5E/C0DE/app/tasks"
	"github.com/cockroachdb/errors"
	"github.com/danielgtaylor/huma/v2"
)

type createTaskRequest struct {
	Body tasks.CreateTaskIn
}

type updateTaskRequest struct {
	Body tasks.UpdateTaskIn
	ID   int64 `path:"id"`
}

type listTasksRequest struct {
	After int64 `doc:"return tasks with ids after this one; use the previous page's next" minimum:"0" query:"after"`
	Limit int   `default:"50" doc:"how many tasks to return" maximum:"100" minimum:"1" query:"limit"`
}

type taskRequest struct {
	ID int64 `path:"id"`
}

type taskResponse struct {
	Body tasks.Task
}

type tasksResponse struct {
	Body tasks.TaskPage
}

type handlers struct {
	tasks *tasks.Service
}

func registerTasks(api huma.API, t handlers) {
	huma.Register(api, huma.Operation{DefaultStatus: http.StatusCreated, Method: http.MethodPost, OperationID: "create-task", Path: "/tasks", Summary: "Create a task", Tags: []string{"tasks"}}, t.create)
	huma.Register(api, huma.Operation{Method: http.MethodGet, OperationID: "list-tasks", Path: "/tasks", Summary: "List tasks", Tags: []string{"tasks"}}, t.list)
	huma.Register(api, huma.Operation{Method: http.MethodGet, OperationID: "get-task", Path: "/tasks/{id}", Summary: "Get a task", Tags: []string{"tasks"}}, t.get)
	huma.Register(api, huma.Operation{Method: http.MethodPatch, OperationID: "update-task", Path: "/tasks/{id}", Summary: "Update a task", Tags: []string{"tasks"}}, t.update)
	huma.Register(api, huma.Operation{DefaultStatus: http.StatusNoContent, Method: http.MethodDelete, OperationID: "delete-task", Path: "/tasks/{id}", Summary: "Delete a task", Tags: []string{"tasks"}}, t.delete)
}

func (t handlers) create(ctx context.Context, in *createTaskRequest) (*taskResponse, error) {
	return respond(t.tasks.Create(ctx, in.Body))
}

func (t handlers) list(ctx context.Context, in *listTasksRequest) (*tasksResponse, error) {
	page, err := t.tasks.Page(ctx, in.After, in.Limit)
	switch {
	case errors.Is(err, tasks.ErrInvalidLimit):
		return nil, huma.Error422UnprocessableEntity(err.Error())
	case err != nil:
		return nil, err
	}
	return &tasksResponse{Body: page}, nil
}

func (t handlers) get(ctx context.Context, in *taskRequest) (*taskResponse, error) {
	return respond(t.tasks.Get(ctx, in.ID))
}

func (t handlers) update(ctx context.Context, in *updateTaskRequest) (*taskResponse, error) {
	return respond(t.tasks.Update(ctx, in.ID, in.Body))
}

func (t handlers) delete(ctx context.Context, in *taskRequest) (*struct{}, error) {
	_, err := respond(t.tasks.Delete(ctx, in.ID))
	return nil, err
}

func respond(task tasks.Task, err error) (*taskResponse, error) {
	switch {
	case errors.Is(err, tasks.ErrNotFound):
		return nil, huma.Error404NotFound("task not found")
	case errors.Is(err, tasks.ErrInvalidTitle):
		return nil, huma.Error422UnprocessableEntity(err.Error())
	case err != nil:
		return nil, err
	}
	return &taskResponse{Body: task}, nil
}
