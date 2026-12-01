package god

import (
	"bytes"
	"encoding/json"
	"os"
	"time"

	"github.com/DEADBA5E/C0DE/rnc"
	"github.com/cockroachdb/errors"
	"github.com/tailscale/hujson"
)

const configFile = ".config/god.jsonc"

func defaultConfig() config {
	return config{
		Commits:   commitConfig{Areas: true, SkipAuthors: []string{"dependabot[bot]", "renovate[bot]"}, Width: 72},
		Contracts: contractConfig{Enabled: true},
		Test:      testConfig{Budget: duration(time.Second), PackageBudget: duration(10 * time.Second)},
	}
}

type config struct {
	Commits   commitConfig   `json:"commits"`
	Contracts contractConfig `json:"contracts"`
	Test      testConfig     `json:"test"`
}

type commitConfig struct {
	Areas       bool     `json:"areas"`
	SkipAuthors []string `json:"skipAuthors"`
	Style       string   `json:"style"`
	Width       int      `json:"width"`
	style       rnc.Pattern
}

type contractConfig struct {
	Enabled bool `json:"enabled"`
}

type testConfig struct {
	Budget        duration `json:"budget"`
	PackageBudget duration `json:"packageBudget"`
}

type duration time.Duration

func (d *duration) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return errors.Newf("duration %s: want a string such as \"1s\", or \"0\" for no limit", data)
	}
	parsed, err := time.ParseDuration(s)
	*d = duration(parsed)
	return err
}

func loadConfig() (config, error) {
	data, err := os.ReadFile(configFile)
	if errors.Is(err, os.ErrNotExist) {
		return parseConfig(nil)
	}
	if err != nil {
		return config{}, err
	}
	return parseConfig(data)
}

func loadConfigAt(rev string) (config, error) {
	if rev == "" {
		return loadConfig()
	}
	data, err := fileAt(rev, configFile)
	if err != nil {
		return config{}, err
	}
	return parseConfig([]byte(data))
}

func parseConfig(data []byte) (config, error) {
	cfg := defaultConfig()
	if len(data) == 0 {
		return cfg, nil
	}
	standard, err := hujson.Standardize(data)
	if err != nil {
		return config{}, errors.Wrap(err, configFile)
	}
	decoder := json.NewDecoder(bytes.NewReader(standard))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return config{}, errors.Wrap(err, configFile)
	}
	if cfg.Commits.Style != "" {
		if cfg.Commits.style, err = rnc.Parse(cfg.Commits.Style); err != nil {
			return config{}, errors.Wrapf(err, "%s: commits.style", configFile)
		}
	}
	return cfg, nil
}
