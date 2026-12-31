// Package hostmodel is a finite stand-in for the host of an async component:
// it performs effects in order, holds requests, and lets a proof answer them in
// any order and answer them again. It numbers requests itself, so a proof can tell which reply is
// obsolete without asking the component being proved.
package hostmodel

import "github.com/darrenoakey/uiproof/async"

// Capacity is how many requests can be sent.
const Capacity = 8

// Ending says how a request ended. The zero value is Held.
type Ending int

// The endings of a request. An ended request stays known, so that its reply can
// arrive again.
const (
	Held     Ending = 0
	Answered Ending = 1
	Failed   Ending = 2
)

// Request is one request. Serial counts from 1; zero means none.
type Request struct {
	Serial     int
	Generation int64
	Ending     Ending
}

// Host is the surface and every request sent, oldest first.
type Host[V comparable] struct {
	Surface  V
	Requests [Capacity]Request
	Sent     int
}

// Perform carries out effects in order. An effect it does not know, or one
// request too many, panics: the checker then reports no verdict.
func (h Host[V]) Perform(effects []async.Effect[V]) Host[V] {
	for _, effect := range effects {
		switch effect.Kind {
		case async.Commit:
			h.Surface = effect.View
		case async.Fetch:
			h.Requests[h.Sent] = Request{Serial: h.Sent + 1, Generation: effect.Generation}
			h.Sent++
		default:
			panic("hostmodel: unknown effect")
		}
	}
	return h
}

// End records how a held request ended. Ending it again changes nothing.
func (h Host[V]) End(serial int, ending Ending) Host[V] {
	if h.Requests[serial-1].Ending == Held {
		h.Requests[serial-1].Ending = ending
	}
	return h
}
