package spec

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// counter is a real two-event model: add one or add two, up to a limit.
type counter struct{ N int }

func counterModel(limit int) Model[counter, string, int] {
	return Model[counter, string, int]{
		Name: "counter", Bounds: []string{"small"},
		Events: func(c counter) ([]string, int) {
			if c.N >= limit {
				return nil, 2
			}
			return []string{"one", "two"}, 0
		},
		Apply: func(c counter, e string) (counter, int) {
			by := map[string]int{"one": 1, "two": 2}[e]
			return counter{c.N + by}, by
		},
		Show: func(c counter) string { return strings.Repeat("|", c.N) },
	}
}

const scenario = "Feature: f\nScenario: s\nGiven any\nWhen one\nThen small\n"

func counterSuite(m Model[counter, string, int], feature string, most int) *Suite[counter, string, int] {
	s := NewSuite(m)
	s.Given("any", func(counter) bool { return true })
	s.When("one", func(_ counter, e string) bool { return e == "one" })
	s.Then("small", func(t Transition[counter, string, int]) error {
		if t.After.N > most {
			return errors.New("too big")
		}
		return nil
	})
	s.Feature("f.feature", feature)
	return s
}

func prove(s *Suite[counter, string, int]) Report { return s.Prove(context.Background(), 1000) }

func TestProvedAndShortestViolation(t *testing.T) {
	if r := prove(counterSuite(counterModel(6), scenario, 6)); r.Status() != Proved || r.States != 8 || r.Suppressed != 4 {
		t.Fatalf("%+v", r)
	}
	r := prove(counterSuite(counterModel(6), scenario, 4))
	if r.Status() != Violated {
		t.Fatalf("%+v", r)
	}
	var events []string
	for _, step := range r.Results[0].Violation.Trace {
		events = append(events, step.Event)
	}
	if !slices.Equal(events, []string{"two", "two", "one"}) {
		t.Fatalf("trace %v is not the shortest", events)
	}
}

func TestEverythingUndecidedFailsClosed(t *testing.T) {
	cases := map[string]struct {
		suite func() *Suite[counter, string, int]
		want  Status
		says  string
	}{
		"unbound step": {func() *Suite[counter, string, int] {
			return counterSuite(counterModel(6), scenario+"And unheard of\n", 6)
		}, Invalid, "no clause is bound"},
		"vacuous": {func() *Suite[counter, string, int] {
			m := counterModel(6)
			m.Events = func(c counter) ([]string, int) {
				if c.N >= 6 {
					return nil, 0
				}
				return []string{"two"}, 0
			}
			return counterSuite(m, scenario, 6)
		}, Invalid, "vacuous"},
		"unused clause": {func() *Suite[counter, string, int] {
			s := counterSuite(counterModel(6), scenario, 6)
			s.Given("forgotten", func(counter) bool { return true })
			return s
		}, Unknown, "no scenario uses"},
		"clause bound twice": {func() *Suite[counter, string, int] {
			s := counterSuite(counterModel(6), scenario, 6)
			s.Given("any", func(counter) bool { return false })
			return s
		}, Unknown, "bound twice"},
		"too many states": {func() *Suite[counter, string, int] {
			return counterSuite(counterModel(5000), scenario, 6000)
		}, Unknown, "more than 1000 states"},
		"model depends on more than its input": {func() *Suite[counter, string, int] {
			m, calls := counterModel(6), 0
			m.Apply = func(c counter, _ string) (counter, int) { calls++; return counter{c.N + calls}, 0 }
			return counterSuite(m, scenario, 6)
		}, Unknown, "not a function"},
		"panic": {func() *Suite[counter, string, int] {
			m := counterModel(6)
			m.Apply = func(counter, string) (counter, int) { panic("boom") }
			return counterSuite(m, scenario, 6)
		}, Unknown, "boom"},
		"no bounds": {func() *Suite[counter, string, int] {
			m := counterModel(6)
			m.Bounds = nil
			return counterSuite(m, scenario, 6)
		}, Unknown, "states no bounds"},
		"no feature": {func() *Suite[counter, string, int] { return NewSuite(counterModel(6)) }, Unknown, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := prove(c.suite())
			said := r.Problem
			for _, result := range r.Results {
				said += result.Detail
			}
			if r.Status() != c.want || !strings.Contains(said, c.says) || ExitCode([]Report{r}) != 2 {
				t.Fatalf("status %s, exit %d, said %q", r.Status(), ExitCode([]Report{r}), said)
			}
		})
	}
	if ExitCode(nil) != 2 || (Report{Results: []Result{{Status: "fine"}}}).Status() != Unknown {
		t.Fatal("no reports, or a status nobody defined, counted as success")
	}
}

func TestTimeoutGivesNoVerdict(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	if r := counterSuite(counterModel(6), scenario, 6).Prove(ctx, 1000); r.Status() != Unknown || !strings.Contains(r.Problem, "deadline") {
		t.Fatalf("%+v", r)
	}
}

func TestStateThatCanHideIsRefused(t *testing.T) {
	type leaky struct{ At [2]*int }
	s := NewSuite(Model[leaky, string, int]{Name: "leaky", Bounds: []string{"none"}})
	if r := s.Prove(context.Background(), 10); r.Status() != Unknown || !strings.Contains(r.Problem, "*int") {
		t.Fatalf("%+v", r)
	}
}

func TestFeatureSyntaxIsNeverIgnored(t *testing.T) {
	const head = "Feature: f\nwords about it\n"
	for name, text := range map[string]string{
		"tag":                 head + "@skip\nScenario: s\nGiven any\nWhen one\nThen small\n",
		"tag inside":          scenario + "@skip\n",
		"outline":             head + "Scenario Outline: s\nGiven any\n",
		"background":          head + "Background:\nGiven any\n",
		"table":               scenario + "| a |\n",
		"step before":         head + "Given any\nScenario: s\n",
		"no scenario":         head,
		"same name twice":     scenario + "Scenario: s\nGiven any\nWhen one\nThen small\n",
		"unknown word":        scenario + "Maybe small\n",
		"empty step":          scenario + "Then\n",
		"nothing":             "",
		"and without a step":  head + "Scenario: s\nAnd any\n",
		"lower case keywords": scenario + "then small\n",
	} {
		if _, err := ParseFeature("f.feature", text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, steps := range map[string]string{
		"no then":         "Given any\nWhen one\n",
		"no when":         "Given any\nThen small\n",
		"no given":        "When one\nThen small\n",
		"given at end":    "Given any\nWhen one\nThen small\nGiven any\n",
		"no steps at all": "",
	} {
		r := prove(counterSuite(counterModel(6), head+"Scenario: s\n"+steps, 6))
		if len(r.Results) != 1 || r.Results[0].Status != Invalid {
			t.Errorf("%s: %+v", name, r)
		}
	}
}
