package handlers

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
)

type Task struct{ Title string }

type TaskOut struct{ Title string }

type CreateTaskIn struct{ Title string }

type CreateTaskInput struct{ Title string }

type CreateTask struct{ Title string }

type TaskResponse struct{ Title string }

type createRequest struct{ Body CreateTaskIn }

type taskResponse struct{ Body Task }

type tasksResponse struct{ Body []*TaskOut }

type idRequest struct{ ID int64 }

type rawResponse struct{ Body []byte }

func handler[I, O any](context.Context, *I) (*O, error) { return nil, nil }

func register(api huma.API) {
	huma.Register(api, huma.Operation{}, handler[createRequest, taskResponse])
	huma.Get(api, "/tasks", handler[idRequest, tasksResponse])
	huma.Get(api, "/raw", handler[idRequest, rawResponse])
	huma.Register(api, huma.Operation{}, handler[struct{ Body CreateTaskInput }, taskResponse])        // want `apitypes: request body CreateTaskInput must not end in Input`
	huma.Register(api, huma.Operation{}, handler[struct{ Body CreateTask }, taskResponse])             // want `apitypes: request body CreateTask must end in In`
	huma.Register(api, huma.Operation{}, handler[createRequest, struct{ Body CreateTaskIn }])          // want `apitypes: response body CreateTaskIn must not end in In`
	huma.Register(api, huma.Operation{}, handler[createRequest, struct{ Body []TaskResponse }])        // want `apitypes: response body TaskResponse must not end in Response`
	huma.Register(api, huma.Operation{}, handler[struct{ Body struct{ Title string } }, taskResponse]) // want `apitypes: request body must be a named type`
}
