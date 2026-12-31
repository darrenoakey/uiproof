package spec

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
)

// Model is a finite transition system. S and E are plain values: a pointer,
// map, channel, function or interface in either is refused, because it could
// hold state the checker does not see.
type Model[S, E comparable, O any] struct {
	Name    string
	Bounds  []string // what limits the model, in words, for the report
	Initial S
	// Events lists what can happen next and counts what the bounds leave out.
	Events func(S) (enabled []E, suppressed int)
	// Apply performs one event. It must depend on its arguments only.
	Apply func(S, E) (S, O)
	// Show describes the visible surface, for traces.
	Show func(S) string
}

// Transition is one event with the states around it and what it did.
type Transition[S, E comparable, O any] struct {
	Before S
	Event  E
	Out    O
	After  S
}

type clause[S, E comparable, O any] struct {
	role   Role
	source string
	used   bool
	given  func(S) bool
	when   func(S, E) bool
	then   func(Transition[S, E, O]) error
	always func(S) error
}

// Suite binds the steps of feature files to typed clauses over one model.
type Suite[S, E comparable, O any] struct {
	model    Model[S, E, O]
	clauses  map[Role]map[string]*clause[S, E, O]
	features []loaded
	problems []string
}

type loaded struct {
	Feature
	sha string
}

// NewSuite returns an empty suite over a model.
func NewSuite[S, E comparable, O any](model Model[S, E, O]) *Suite[S, E, O] {
	s := &Suite[S, E, O]{model: model, clauses: map[Role]map[string]*clause[S, E, O]{RoleGiven: {}, RoleWhen: {}, RoleThen: {}}}
	for _, t := range []reflect.Type{reflect.TypeFor[S](), reflect.TypeFor[E]()} {
		if at := hidden(t); at != "" {
			s.problems = append(s.problems, fmt.Sprintf("model type %s is not a plain value: it holds %s", t, at))
		}
	}
	if len(model.Bounds) == 0 {
		s.problems = append(s.problems, "the model states no bounds")
	}
	return s
}

// hidden names the first part of a type that can hold state outside its value.
func hidden(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Struct:
		for i := range t.NumField() {
			if at := hidden(t.Field(i).Type); at != "" {
				return at
			}
		}
	case reflect.Array:
		return hidden(t.Elem())
	case reflect.Pointer, reflect.Interface, reflect.Chan, reflect.Func, reflect.Map, reflect.Slice, reflect.UnsafePointer:
		return t.String()
	}
	return ""
}

func (s *Suite[S, E, O]) bind(role Role, text string, c clause[S, E, O]) {
	_, file, line, _ := runtime.Caller(2)
	if filepath.IsAbs(file) { // not built with -trimpath
		file = filepath.Base(file)
	}
	c.role, c.source = role, fmt.Sprintf("%s:%d", file, line)
	if _, taken := s.clauses[role][text]; taken || text == "" {
		s.problems = append(s.problems, fmt.Sprintf("%s: %s %q is empty or bound twice", c.source, role, text))
		return
	}
	s.clauses[role][text] = &c
}

// Given binds a condition on the state just before the next When.
func (s *Suite[S, E, O]) Given(text string, holds func(S) bool) {
	s.bind(RoleGiven, text, clause[S, E, O]{given: holds})
}

// When binds a set of events. Any other events may happen before it.
func (s *Suite[S, E, O]) When(text string, matches func(before S, event E) bool) {
	s.bind(RoleWhen, text, clause[S, E, O]{when: matches})
}

// Then binds what must be true of every transition its When matched. The error
// says what was found instead.
func (s *Suite[S, E, O]) Then(text string, check func(Transition[S, E, O]) error) {
	s.bind(RoleThen, text, clause[S, E, O]{then: check})
}

// Always binds a Then that must be true of every reachable state, whether or
// not the scenario got there.
func (s *Suite[S, E, O]) Always(text string, check func(S) error) {
	s.bind(RoleThen, text, clause[S, E, O]{always: check})
}

// Feature adds a feature file by content.
func (s *Suite[S, E, O]) Feature(file, text string) {
	feature, err := ParseFeature(file, text)
	if err != nil {
		s.problems = append(s.problems, err.Error())
		return
	}
	s.features = append(s.features, loaded{feature, fmt.Sprintf("%x", sha256.Sum256([]byte(text)))})
}
