package api

import (
	"net/http"

	"dead/db"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

func Config() huma.Config {
	config := huma.DefaultConfig("Dead Tasks", "0.1.0")
	config.CreateHooks = nil
	return config
}

func New(mux *http.ServeMux, queries *db.Queries) huma.API {
	api := humago.New(mux, Config())
	Register(api, queries)
	return api
}

func Register(api huma.API, queries *db.Queries) {
	registerTasks(api, tasks{queries: queries})
}

func Spec() ([]byte, error) {
	return New(http.NewServeMux(), nil).OpenAPI().YAML()
}
