// Package async holds the transitions of UI that waits for replies. They are
// plain values: a transition returns the next component and the effects a host
// must perform in order. A running application and the UIProof model checker use
// these same transitions.
package async

import "github.com/darrenoakey/uiproof/async/slotrule"

// EffectKind says what a host has to do.
type EffectKind int

// The effects a transition can ask for. The zero value is not an effect.
const (
	Commit EffectKind = 1 // put View on the surface
	Fetch  EffectKind = 2 // send the request identified by Generation
)

// Effect is one step for the host. Steps are performed in the order given.
type Effect[V any] struct {
	Kind       EffectKind
	View       V
	Generation int64
}

func commit[V any](view V) Effect[V] { return Effect[V]{Kind: Commit, View: view} }

func fetch[V any](generation int64) Effect[V] {
	return Effect[V]{Kind: Fetch, Generation: generation}
}

// Reply is the answer to one request. A non-empty Problem means it failed.
type Reply[T comparable] struct {
	Generation int64
	Value      T
	Problem    string
}

// Slot holds content that arrives later. The zero value is empty.
type Slot[T comparable] struct {
	phase      slotrule.Phase
	generation int64
	value      T
	problem    string
}

// Begin starts a load and returns the generation its reply must carry.
func (s Slot[T]) Begin() (next Slot[T], generation int64, started bool) {
	phase, generation, started := slotrule.Begin(s.phase, s.generation)
	if !started {
		return s, 0, false
	}
	return Slot[T]{phase: phase, generation: generation}, generation, true
}

// Reset empties the slot and abandons any awaited reply.
func (s Slot[T]) Reset() Slot[T] {
	phase, generation := slotrule.Reset(s.phase, s.generation)
	return Slot[T]{phase: phase, generation: generation}
}

// Collapse keeps ready content and abandons anything else.
func (s Slot[T]) Collapse() Slot[T] {
	phase, generation := slotrule.Collapse(s.phase, s.generation)
	next := Slot[T]{phase: phase, generation: generation}
	if phase == slotrule.Ready {
		next.value = s.value
	}
	return next
}

// Settle takes a reply, or reports that it is obsolete and changes nothing.
func (s Slot[T]) Settle(reply Reply[T]) (next Slot[T], accepted bool) {
	phase, accepted := slotrule.Settle(s.phase, s.generation, reply.Generation, reply.Problem != "")
	if !accepted {
		return s, false
	}
	next = Slot[T]{phase: phase, generation: s.generation, problem: reply.Problem}
	if phase == slotrule.Ready {
		next.value = reply.Value
	}
	return next, true
}

// Awaits reports whether a reply of this generation would land.
func (s Slot[T]) Awaits(generation int64) bool {
	_, accepted := slotrule.Settle(s.phase, s.generation, generation, false)
	return accepted
}

// Content is what a slot shows. At most one of Busy, Loaded and Problem is set.
type Content[T comparable] struct {
	Busy    bool
	Loaded  bool
	Value   T
	Problem string
}

// Content returns what the slot shows.
func (s Slot[T]) Content() Content[T] {
	switch s.phase {
	case slotrule.Loading:
		return Content[T]{Busy: true}
	case slotrule.Ready:
		return Content[T]{Loaded: true, Value: s.value}
	case slotrule.Failed:
		return Content[T]{Problem: s.problem}
	}
	return Content[T]{}
}
