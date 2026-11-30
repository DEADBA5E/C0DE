package main

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"neui.dev/provider/claude"
)

const oauthBeta = "oauth-2025-04-20"

func auth() []claude.Option {
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		return nil
	}
	return []claude.Option{claude.WithAPIKey(""), claude.WithBeta(oauthBeta), claude.WithHTTPClient(&http.Client{Transport: &antToken{}})}
}

type antToken struct {
	fetched time.Time
	mu      sync.Mutex
	token   string
}

func (a *antToken) current(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && time.Since(a.fetched) < time.Minute {
		return a.token, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ant", "auth", "print-credentials", "--access-token").Output()
	if err != nil {
		return "", errors.Wrap(err, "ant auth print-credentials; set ANTHROPIC_API_KEY or run ant auth login")
	}
	a.token, a.fetched = strings.TrimSpace(string(out)), time.Now()
	return a.token, nil
}

func (a *antToken) RoundTrip(r *http.Request) (*http.Response, error) {
	token, err := a.current(r.Context())
	if err != nil {
		return nil, err
	}
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+token)
	return http.DefaultTransport.RoundTrip(r)
}
