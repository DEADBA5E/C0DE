package tasks

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DEADBA5E/C0DE/app/db"
	"github.com/cockroachdb/errors"
)

const (
	MaxPage  = 100
	MaxTitle = 200
)

var (
	ErrInvalidLimit = errors.Newf("page limit must be 1 to %d", MaxPage)
	ErrInvalidTitle = errors.Newf("task title must be 1 to %d characters", MaxTitle)
	ErrNotFound     = errors.New("task not found")
)

type Task struct {
	CreatedAt time.Time `json:"created_at"`
	Done      bool      `json:"done"`
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateTaskIn struct {
	Title string `description:"what to do" json:"title" maxLength:"200" minLength:"1"`
}

type TaskPage struct {
	Items []Task `json:"items" nullable:"false"`
	Next  *int64 `doc:"pass as after to get the next page; absent on the last page" json:"next,omitempty"`
}

type UpdateTaskIn struct {
	Done  *bool   `description:"whether the task is done" json:"done,omitempty"`
	Title *string `description:"the new title" json:"title,omitempty" maxLength:"200" minLength:"1"`
}

type Service struct {
	OnChange func(ctx context.Context)
	Queries  *db.Queries
}

func (s *Service) List(ctx context.Context) ([]Task, error) {
	rows, err := s.Queries.ListTasks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Task, 0, len(rows))
	for _, row := range rows {
		out = append(out, newTask(row))
	}
	return out, nil
}

func (s *Service) Page(ctx context.Context, after int64, limit int) (TaskPage, error) {
	if limit < 1 || limit > MaxPage {
		return TaskPage{}, ErrInvalidLimit
	}
	rows, err := s.Queries.ListTasksAfter(ctx, db.ListTasksAfterParams{ID: after, Limit: int64(limit + 1)})
	if err != nil {
		return TaskPage{}, err
	}
	page := TaskPage{Items: make([]Task, 0, min(len(rows), limit))}
	for _, row := range rows[:min(len(rows), limit)] {
		page.Items = append(page.Items, newTask(row))
	}
	if len(rows) > limit {
		page.Next = &page.Items[limit-1].ID
	}
	return page, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Task, error) {
	return found(s.Queries.GetTask(ctx, id))
}

func (s *Service) Create(ctx context.Context, in CreateTaskIn) (Task, error) {
	if !validTitle(in.Title) {
		return Task{}, ErrInvalidTitle
	}
	now := db.Now()
	return s.changed(ctx)(found(s.Queries.CreateTask(ctx, db.CreateTaskParams{CreatedAt: now, Title: in.Title, UpdatedAt: now})))
}

func (s *Service) Update(ctx context.Context, id int64, in UpdateTaskIn) (Task, error) {
	params := db.UpdateTaskParams{ID: id, UpdatedAt: db.Now()}
	if in.Title != nil {
		if !validTitle(*in.Title) {
			return Task{}, ErrInvalidTitle
		}
		params.Title = sql.NullString{String: *in.Title, Valid: true}
	}
	if in.Done != nil {
		params.Done = sql.NullBool{Bool: *in.Done, Valid: true}
	}
	return s.changed(ctx)(found(s.Queries.UpdateTask(ctx, params)))
}

func (s *Service) Delete(ctx context.Context, id int64) (Task, error) {
	task, err := s.Get(ctx, id)
	if err != nil {
		return Task{}, err
	}
	n, err := s.Queries.DeleteTask(ctx, id)
	switch {
	case err != nil:
		return Task{}, err
	case n == 0:
		return Task{}, ErrNotFound
	}
	return s.changed(ctx)(task, nil)
}

func (s *Service) changed(ctx context.Context) func(Task, error) (Task, error) {
	return func(task Task, err error) (Task, error) {
		if err == nil && s.OnChange != nil {
			s.OnChange(ctx)
		}
		return task, err
	}
}

func validTitle(title string) bool {
	return strings.TrimSpace(title) != "" && utf8.RuneCountInString(title) <= MaxTitle
}

func found(task db.Task, err error) (Task, error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Task{}, ErrNotFound
	case err != nil:
		return Task{}, err
	}
	return newTask(task), nil
}

func newTask(task db.Task) Task {
	return Task{CreatedAt: task.CreatedAt.Time, Done: task.Done, ID: task.ID, Title: task.Title, UpdatedAt: task.UpdatedAt.Time}
}
