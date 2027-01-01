package sourceproof

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

// A synthetic adapter tests only the Go search control flow. It is not a
// verifier backend: production must supply the actual JS spec/source realm.
type searchFixture struct {
	ended    []string
	violate  string
	escaped  []string
	lateWork bool
}

type searchWorld struct {
	host  *searchFixture
	trace string
}

func (f *searchFixture) Start() (World, error) {
	return &searchWorld{host: f}, nil
}
func (f *searchFixture) Idle() error                   { return nil }
func (f *searchFixture) ResetRejections() error        { return nil }
func (f *searchFixture) Rejections() ([]string, error) { return f.escaped, nil }
func (f *searchFixture) SameMark(a, b any) (bool, error) {
	return !f.lateWork && a == b, nil // these fixture marks are strings
}
func (w *searchWorld) Check(_ *Event) (string, string, error) {
	if w.trace != "" && w.trace == w.host.violate {
		return "fixture invariant", "", nil
	}
	return "", "", nil
}
func (w *searchWorld) Choices() ([]Event, error) {
	var out []Event
	for _, label := range []string{"A", "B"} {
		if !strings.Contains(w.trace, label) {
			out = append(out, Event{Label: label})
		}
	}
	return out, nil
}
func (w *searchWorld) Advance(event Event) error {
	w.trace += event.Label
	if len(w.trace) == 2 {
		w.host.ended = append(w.host.ended, w.trace)
	}
	return nil
}
func (w *searchWorld) Mark() (any, error) { return w.trace, nil }

func fixtureLimits(any bool) SearchLimits {
	return SearchLimits{MaxPaths: 100, Late: func() bool { return false }, Any: any}
}

func TestExploreReplaysEveryOrderAndCountsNewStates(t *testing.T) {
	host := &searchFixture{}
	result, err := Explore(context.Background(), host, fixtureLimits(false))
	if err != nil {
		t.Fatal(err)
	}
	if result != (SearchResult{Paths: 2, Events: 4, States: 5, Longest: 2}) {
		t.Fatalf("wrong search receipt: %+v", result)
	}
	if !reflect.DeepEqual(host.ended, []string{"AB", "BA"}) {
		t.Fatalf("wrong DFS order: %v", host.ended)
	}
}

func TestExploreFindsShortestAndRefusesLateWork(t *testing.T) {
	host := &searchFixture{violate: "B"}
	got, err := Explore(context.Background(), host, fixtureLimits(false))
	if err != nil || got.Violation == nil || !reflect.DeepEqual(got.Violation.Trace, []string{"B"}) {
		t.Fatalf("wrong shortest violation: %+v: %v", got, err)
	}
	host = &searchFixture{lateWork: true}
	if _, err := Explore(context.Background(), host, fixtureLimits(false)); err == nil || !strings.Contains(err.Error(), "outside the proof") {
		t.Fatalf("did not refuse uncontrolled work: %v", err)
	}
	host = &searchFixture{escaped: []string{"unhandled"}}
	got, err = Explore(context.Background(), host, fixtureLimits(true))
	if err != nil || got.Violation == nil || got.Violation.Because != "a promise was rejected and nobody handled it: unhandled" {
		t.Fatalf("did not preserve unhandled rejection: %+v: %v", got, err)
	}
}
