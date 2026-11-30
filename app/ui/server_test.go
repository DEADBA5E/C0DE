package ui

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/DEADBA5E/C0DE/app/db"
	"github.com/DEADBA5E/C0DE/app/tasks"
	"neui.dev/api"
	"neui.dev/nekit"
)

type stubProvider struct{}

func (stubProvider) Model() api.Model { return api.Model{Name: "stub"} }

func (stubProvider) Stream(context.Context, api.Request) <-chan api.Event {
	events := make(chan api.Event)
	close(events)
	return events
}

func newServer(t *testing.T, titles ...string) (*httptest.Server, *tasks.Service) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	threadsDB, err := db.Connect(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { threadsDB.Close() })
	threads, err := nekit.NewSQLiteMessages(threadsDB)
	if err != nil {
		t.Fatal(err)
	}
	service := &tasks.Service{Queries: db.New(conn)}
	for _, title := range titles {
		if _, err := service.Create(ctx, tasks.CreateTaskIn{Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(Handler(db.New(conn), threads, stubProvider{}))
	t.Cleanup(server.Close)
	return server, service
}
