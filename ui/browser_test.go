package ui

import (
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
			name  string
			title string
		}{
			{name: "add, complete and delete", title: "buy milk"},
		}
		browser := newBrowser(t)
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				server, _ := newServer(t)
				page := browser.MustPage(server.URL).Timeout(15 * time.Second)
				t.Cleanup(func() { page.Close() })
				page.MustElement(`input[name="title"]`).MustInput(tc.title)
				page.MustElement("button.primary").MustClick()
				page.MustElementR("li span", tc.title)
				page.MustElement("button.check").MustClick()
				page.MustElementR("li.done span", tc.title)
				page.MustElement(`button[aria-label="Delete"]`).MustClick()
				page.MustElementR("p.empty", "Nothing to do")
			})
		}
	})
}
