// Package gate proves an application's UI and only then builds it.
package gate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
)

// Config says what to prove and what to build. Paths are relative to the module.
type Config struct {
	Name        string              `json:"name"`
	App         string              `json:"app"`
	Proof       string              `json:"proof"`       // the proof program; its features directory holds every scenario
	Transitions []string            `json:"transitions"` // packages the application and the proof share
	Scalar      map[string][]string `json:"scalar"`      // package to GoProof obligations
	Limits      Limits              `json:"limits"`
	Mutants     []Mutant            `json:"mutants"`
}

// Limits stop a run. Reaching one is a refusal.
type Limits struct {
	MaxStates      int `json:"max_states"`
	ModelSeconds   int `json:"model_seconds"`
	SolveSeconds   int `json:"solve_seconds"`
	CommandSeconds int `json:"command_seconds"`
}

// Mutant is a deliberate fault that the proof has to find.
type Mutant struct {
	Name       string `json:"name"`
	File       string `json:"file"`
	Old        string `json:"old"`
	New        string `json:"new"`
	Scenario   string `json:"scenario"`             // a scenario that must be violated
	Events     int    `json:"events"`               // the length of its shortest trace
	Obligation string `json:"obligation,omitempty"` // a GoProof obligation that must fail as well
}

var plainName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func parseConfig(data []byte) (Config, error) {
	var c Config
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return c, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return c, errors.New("text after the configuration")
	}
	paths := append([]string{c.App, c.Proof}, c.Transitions...)
	for path, obligations := range c.Scalar {
		if len(obligations) == 0 {
			return c, fmt.Errorf("scalar package %s names no obligations", path)
		}
		paths = append(paths, path)
	}
	names := map[string]bool{}
	for _, m := range c.Mutants {
		if !plainName.MatchString(m.Name) || names[m.Name] || m.Old == "" || m.Old == m.New || m.Scenario == "" || m.Events < 1 {
			return c, fmt.Errorf("mutant %q is incomplete or named twice", m.Name)
		}
		names[m.Name] = true
		paths = append(paths, m.File)
	}
	for _, path := range paths {
		if !filepath.IsLocal(path) || filepath.ToSlash(filepath.Clean(path)) != path || strings.HasPrefix(path, "-") {
			return c, fmt.Errorf("%q is not a clean path inside the module", path)
		}
	}
	l := c.Limits
	switch {
	case !plainName.MatchString(c.Name):
		return c, fmt.Errorf("name %q is not a plain name", c.Name)
	case len(c.Transitions) == 0 || len(c.Scalar) == 0:
		return c, errors.New("transitions and scalar must not be empty")
	case l.MaxStates < 1 || l.ModelSeconds < 1 || l.SolveSeconds < 1 || l.SolveSeconds > 60 || l.CommandSeconds < 1:
		return c, errors.New("every limit must be positive, and solve_seconds at most 60")
	}
	return c, nil
}
