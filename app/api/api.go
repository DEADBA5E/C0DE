package api

import (
	"net/http"

	"github.com/DEADBA5E/C0DE/app/tasks"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

func Config() huma.Config {
	config := huma.DefaultConfig("Dead Tasks", "0.1.0")
	config.CreateHooks = nil
	return config
}

func New(mux *http.ServeMux, service *tasks.Service) huma.API {
	api := humago.New(mux, Config())
	Register(api, service)
	return api
}

func Register(api huma.API, service *tasks.Service) {
	registerTasks(api, handlers{tasks: service})
}

func Spec() ([]byte, error) {
	return New(http.NewServeMux(), &tasks.Service{}).OpenAPI().YAML()
}
