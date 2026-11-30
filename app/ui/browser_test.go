package ui

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
)

func newBrowser(t *testing.T) *rod.Browser {
	t.Helper()
	l := launcher.New().Headless(true)
	if path, ok := launcher.LookPath(); ok {
		l = l.Bin(path)
	}
	url, err := l.Launch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Kill)
	browser := rod.New().ControlURL(url)
	if err := browser.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { browser.Close() })
	return browser
}

func TestBrowser(t *testing.T) {
	t.Run("todo", func(t *testing.T) {
		if testing.Short() {
			t.Skip("starts a browser")
		}
		tests := []struct {
			name string
			run  func(t *testing.T, page *rod.Page, url string)
		}{
			{name: "add, complete and delete", run: func(t *testing.T, page *rod.Page, _ string) {
				page.MustElement(`input[name="title"]`).MustInput("buy milk")
				page.MustElement("button.primary").MustClick()
				page.MustElementR("li span", "buy milk")
				page.MustElement("button.check").MustClick()
				page.MustElementR("li.done span", "buy milk")
				page.MustElement(`button[aria-label="Delete"]`).MustClick()
				page.MustElementR("p.empty", "Nothing to do")
			}},
			{name: "task added through the API appears", run: func(t *testing.T, page *rod.Page, url string) {
				page.MustElementR("p.empty", "Nothing to do")
				resp, err := http.Post(url+"/tasks", "application/json", strings.NewReader(`{"title":"from the api"}`))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusCreated {
					t.Fatalf("POST /tasks = %d; want 201", resp.StatusCode)
				}
				page.MustElementR("li span", "from the api")
			}},
		}
		browser := newBrowser(t)
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				server, _ := newServer(t)
				page := browser.MustPage(server.URL).Timeout(15 * time.Second)
				t.Cleanup(func() { page.Close() })
				tc.run(t, page, server.URL)
			})
		}
	})
}
