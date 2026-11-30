package ui

import (
	"context"
	"net/http"
	"slices"

	"github.com/DEADBA5E/C0DE/app/api"
	"github.com/DEADBA5E/C0DE/app/db"
	"github.com/DEADBA5E/C0DE/app/tasks"
	"github.com/doors-dev/doors"
	"github.com/doors-dev/gox"
	"neui.dev"
	napi "neui.dev/api"
	"neui.dev/nekit"
)

const prompt = "A todo list. The user's tasks are on the page next to the chat; prefer acting there so they see it happen."

type App struct {
	ask     func(ctx context.Context, in nekit.AskInput) (nekit.AskOutput, error)
	tasks   *tasks.Service
	threads nekit.SQLiteMessages
	version doors.Source[int]
}

type EditTaskIn struct {
	Done  *bool   `description:"whether the task is done" json:"done,omitempty"`
	ID    int64   `description:"the task's id" json:"id" required:"true"`
	Title *string `description:"the new title" json:"title,omitempty" maxLength:"200" minLength:"1"`
}

type DeleteTaskIn struct {
	ID int64 `description:"the task's id" json:"id" required:"true"`
}

type addForm struct {
	Title string `form:"title"`
}

func Handler(queries *db.Queries, threads nekit.SQLiteMessages, provider napi.Provider) http.Handler {
	app := newApp(queries, askUser)
	app.threads = threads
	page := doors.NewApp(func(context.Context, doors.Request) gox.Comp { return app },
		neui.WithProvider(provider),
		neui.WithSystemPrompt(prompt),
		neui.WithTier(neui.TierAssistant),
	)
	mux := http.NewServeMux()
	api.New(mux, app.tasks)
	mux.Handle("/", page)
	return mux
}

func newApp(queries *db.Queries, ask func(ctx context.Context, in nekit.AskInput) (nekit.AskOutput, error)) *App {
	app := &App{ask: ask, version: doors.NewSource(0)}
	app.tasks = &tasks.Service{OnChange: app.changed, Queries: queries}
	return app
}

func askUser(ctx context.Context, in nekit.AskInput) (nekit.AskOutput, error) {
	return neui.ToolAsk(ctx, in, nekit.AskOptions)
}

func (a *App) changed(ctx context.Context) {
	a.version.Mutate(ctx, func(v int) int { return v + 1 })
}

func (a *App) edit(ctx context.Context, in EditTaskIn) (tasks.Task, error) {
	return a.tasks.Update(ctx, in.ID, tasks.UpdateTaskIn{Done: in.Done, Title: in.Title})
}

func (a *App) confirmDelete(ctx context.Context, in DeleteTaskIn) (tasks.Task, error) {
	task, err := a.tasks.Get(ctx, in.ID)
	if err != nil {
		return tasks.Task{}, err
	}
	answer, err := a.ask(ctx, nekit.AskInput{
		Options:  []nekit.AskOption{{Name: "Delete"}, {Name: "Keep"}},
		Question: "Delete " + task.Title + "?",
	})
	if err != nil {
		return tasks.Task{}, err
	}
	if !slices.Contains(answer.Picked, "Delete") {
		return tasks.Task{}, napi.ErrCanceledByUser
	}
	return a.tasks.Delete(ctx, in.ID)
}
