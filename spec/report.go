package spec

import (
	"fmt"
	"io"
)

// Schema names the report format. A reader refuses any other.
const Schema = "uiproof.report/1"

// Status is a verdict. Only Proved counts as success.
type Status string

// The verdicts.
const (
	Proved   Status = "proved"   // holds on every path within the stated bounds
	Violated Status = "violated" // a path breaks it; the trace is a shortest one
	Unknown  Status = "unknown"  // no decision: a limit, a panic, or an impure model
	Invalid  Status = "invalid"  // the scenario or its clauses cannot be checked
)

// Report is what one suite established.
type Report struct {
	Schema      string   `json:"schema"`
	Suite       string   `json:"suite"`
	Bounds      []string `json:"bounds"`
	States      int      `json:"states"`
	Transitions int      `json:"transitions"`
	Depth       int      `json:"depth"`      // events on the longest shortest path
	Suppressed  int      `json:"suppressed"` // events the bounds left out
	Problem     string   `json:"problem,omitempty"`
	Results     []Result `json:"results"`
}

// Result is the verdict on one scenario.
type Result struct {
	File       string     `json:"file"`
	FileSHA256 string     `json:"file_sha256"`
	Scenario   string     `json:"scenario"`
	Line       int        `json:"line"`
	Status     Status     `json:"status"`
	Detail     string     `json:"detail,omitempty"`
	Witnesses  int        `json:"witnesses"` // distinct transitions that completed it
	Violation  *Violation `json:"violation,omitempty"`
}

// Violation is a path that breaks a scenario.
type Violation struct {
	Step   Step        `json:"step"`
	Clause string      `json:"clause"` // where the clause is written
	Reason string      `json:"reason"`
	Start  string      `json:"start"`
	Trace  []TraceStep `json:"trace"`
}

// TraceStep is one event and the surface after it.
type TraceStep struct {
	Event   string `json:"event"`
	Surface string `json:"surface"`
}

// Status returns the worst verdict of the suite.
func (r Report) Status() Status {
	if r.Problem != "" || len(r.Results) == 0 {
		return Unknown
	}
	worst := Proved
	rank := map[Status]int{Proved: 0, Unknown: 1, Invalid: 2, Violated: 3}
	for _, result := range r.Results {
		if n, known := rank[result.Status]; !known {
			return Unknown
		} else if n > rank[worst] {
			worst = result.Status
		}
	}
	return worst
}

// Print writes the report for a person.
func (r Report) Print(w io.Writer) {
	fmt.Fprintf(w, "model %s: %d states, %d transitions, depth %d, %d event(s) left out by the bounds\n",
		r.Suite, r.States, r.Transitions, r.Depth, r.Suppressed)
	for _, bound := range r.Bounds {
		fmt.Fprintf(w, "  bound: %s\n", bound)
	}
	if r.Problem != "" {
		fmt.Fprintf(w, "  unknown: %s\n", r.Problem)
	}
	for _, result := range r.Results {
		fmt.Fprintf(w, "  %-8s %s:%d %s (%d witness transitions)\n", result.Status, result.File, result.Line, result.Scenario, result.Witnesses)
		if result.Detail != "" {
			fmt.Fprintf(w, "           %s\n", result.Detail)
		}
		if v := result.Violation; v != nil {
			fmt.Fprintf(w, "           %s:%d %s %s\n           clause %s\n           because %s\n           shortest trace, %d event(s):\n             0. start -> %s\n",
				result.File, v.Step.Line, v.Step.Role, v.Step.Text, v.Clause, v.Reason, len(v.Trace), v.Start)
			for i, step := range v.Trace {
				fmt.Fprintf(w, "             %d. %s -> %s\n", i+1, step.Event, step.Surface)
			}
		}
	}
}
