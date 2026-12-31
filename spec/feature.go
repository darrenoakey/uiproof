// Package spec proves Given/When/Then scenarios over a finite model. A scenario
// is a claim about every path of the model, not a script of one path.
package spec

import (
	"fmt"
	"strings"
)

// Role is the part a step plays.
type Role string

// The roles a step can have.
const (
	RoleGiven Role = "Given"
	RoleWhen  Role = "When"
	RoleThen  Role = "Then"
)

// Step is one line of a scenario. And and But take the role of the step before.
type Step struct {
	Role Role   `json:"role"`
	Text string `json:"text"`
	Line int    `json:"line"`
}

// Scenario is one claim.
type Scenario struct {
	Name  string `json:"name"`
	Line  int    `json:"line"`
	Steps []Step `json:"steps"`
}

// Feature is one parsed file.
type Feature struct {
	Name      string
	File      string
	Scenarios []Scenario
}

// ParseFeature reads the supported subset of Gherkin: Feature, free text below
// it, Scenario, Given, When, Then, And, But and comments. Everything else is an
// error, tags included, so nothing in a feature file can be quietly ignored.
func ParseFeature(file, text string) (Feature, error) {
	feature := Feature{File: file}
	fail := func(line int, format string, args ...any) (Feature, error) {
		return Feature{}, fmt.Errorf("%s:%d: %s", file, line, fmt.Sprintf(format, args...))
	}
	names := map[string]bool{}
	for i, raw := range strings.Split(text, "\n") {
		number, line := i+1, strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if name, ok := strings.CutPrefix(line, "Feature:"); ok {
			if feature.Name != "" {
				return fail(number, "a second Feature")
			}
			if feature.Name = strings.TrimSpace(name); feature.Name == "" {
				return fail(number, "the feature has no name")
			}
			continue
		}
		if feature.Name == "" {
			return fail(number, "expected Feature:, found %q", line)
		}
		if name, ok := strings.CutPrefix(line, "Scenario:"); ok {
			name = strings.TrimSpace(name)
			if name == "" || names[name] {
				return fail(number, "scenario name %q is empty or used twice", name)
			}
			names[name] = true
			feature.Scenarios = append(feature.Scenarios, Scenario{Name: name, Line: number})
			continue
		}
		word, rest, _ := strings.Cut(line, " ")
		if len(feature.Scenarios) == 0 {
			if unsupported(line) {
				return fail(number, "unsupported syntax %q", line)
			}
			continue // the feature's description
		}
		scenario := &feature.Scenarios[len(feature.Scenarios)-1]
		step := Step{Text: strings.TrimSpace(rest), Line: number}
		switch word {
		case "Given", "When", "Then":
			step.Role = Role(word)
		case "And", "But":
			if len(scenario.Steps) == 0 {
				return fail(number, "%s has no step before it", word)
			}
			step.Role = scenario.Steps[len(scenario.Steps)-1].Role
		default:
			return fail(number, "unsupported syntax %q", line)
		}
		if step.Text == "" {
			return fail(number, "the step has no text")
		}
		scenario.Steps = append(scenario.Steps, step)
	}
	if len(feature.Scenarios) == 0 {
		return fail(1, "no scenarios")
	}
	return feature, nil
}

// unsupported reports a line that means something in full Gherkin, or is a step
// outside a scenario. It must not pass for description text.
func unsupported(line string) bool {
	if strings.HasPrefix(line, "@") || strings.HasPrefix(line, "|") || strings.HasPrefix(line, `"""`) || strings.HasPrefix(line, "* ") {
		return true
	}
	for _, word := range []string{"Background:", "Scenario", "Rule:", "Example", "Given ", "When ", "Then ", "And ", "But "} {
		if strings.HasPrefix(line, word) {
			return true
		}
	}
	return false
}

// block is one When with the Givens that must hold just before it and the Thens
// that must hold just after it.
type block struct {
	givens []Step
	when   Step
	thens  []Step
}

// blocks splits a scenario. It must begin with a Given, end with a Then, and
// have a When before every Then.
func (s Scenario) blocks() ([]block, error) {
	var out []block
	last := Role("")
	for _, step := range s.Steps {
		switch {
		case step.Role == RoleThen && last != RoleWhen && last != RoleThen:
			return nil, fmt.Errorf("line %d: a Then needs a When before it", step.Line)
		case step.Role == RoleThen:
			out[len(out)-1].thens = append(out[len(out)-1].thens, step)
		case step.Role == RoleWhen && last != RoleGiven:
			if last == "" {
				return nil, fmt.Errorf("line %d: a scenario starts with a Given", step.Line)
			}
			out = append(out, block{when: step})
		case step.Role == RoleWhen:
			out[len(out)-1].when = step
		case last != RoleGiven:
			out = append(out, block{givens: []Step{step}})
		default:
			out[len(out)-1].givens = append(out[len(out)-1].givens, step)
		}
		last = step.Role
	}
	if last != RoleThen {
		return nil, fmt.Errorf("line %d: a scenario ends with a Then", s.Line)
	}
	return out, nil
}
