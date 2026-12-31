package main

import (
	"fmt"

	"github.com/darrenoakey/uiproof/async"
	"github.com/darrenoakey/uiproof/async/hostmodel"
	"github.com/darrenoakey/uiproof/spec"
)

const rowPresses = 7

type rowView = async.DisclosureView[int]
type rowEffects = []async.Effect[rowView]

// row is the real component, its host, and what the user is waiting for. A
// request's children are its serial number, so stale content is recognisable.
type row struct {
	Component async.Disclosure[int]
	Host      hostmodel.Host[rowView]
	User      user
	Presses   int
}

// user is what a person expects of the row, worked out from their own presses
// and the replies alone. It never looks at the component, its generations or the
// surface, so it can say when any of those is wrong.
type user struct {
	Open   bool
	Wanted int // the request of the newest opening, while it is held
	Shown  int // the request whose children the row keeps
	Failed bool
}

// press opens or closes. next is the request an opening sends if it needs one.
func (u user) press(next int) user {
	switch {
	case u.Open:
		return user{Shown: u.Shown}
	case u.Shown != 0:
		return user{Open: true, Shown: u.Shown}
	}
	return user{Open: true, Wanted: next}
}

// reply is any reply to a request, first or repeated. Only the wanted one counts.
func (u user) reply(serial int, failed bool) user {
	switch {
	case serial != u.Wanted:
		return u
	case failed:
		return user{Open: true, Failed: true}
	}
	return user{Open: true, Shown: serial}
}

func (u user) expects() rowView {
	if !u.Open {
		return rowView{}
	}
	view := rowView{Expanded: true, Content: async.Content[int]{Busy: u.Wanted != 0, Loaded: u.Shown != 0, Value: u.Shown}}
	if u.Failed {
		view.Content.Problem = unavailable
	}
	return view
}

// event is a press or selection (no request) or the arrival of a reply.
type event struct {
	Do      string
	Request hostmodel.Request
}

func (e event) String() string {
	if e.Request.Serial == 0 {
		return e.Do
	}
	return fmt.Sprintf("%s request %d", e.Do, e.Request.Serial)
}

const (
	press       = "press the row"
	answer      = "reply to"
	fail        = "fail"
	answerAgain = "repeat the reply to"
	failAgain   = "repeat the failure of"
	unavailable = "unavailable"
)

func (e event) failed() bool   { return e.Do == fail || e.Do == failAgain }
func (e event) repeated() bool { return e.Do == answerAgain || e.Do == failAgain }

// arrivals lists every reply that can come next: any ending of a held request,
// and the same reply again for one that has ended.
func arrivals[V comparable](h hostmodel.Host[V]) (events []event) {
	for _, request := range h.Requests[:h.Sent] {
		switch request.Ending {
		case hostmodel.Held:
			events = append(events, event{answer, request}, event{fail, request})
		case hostmodel.Answered:
			events = append(events, event{answerAgain, request})
		case hostmodel.Failed:
			events = append(events, event{failAgain, request})
		}
	}
	return events
}

// arrive records the arrival and returns the reply the component gets.
func arrive[V, T comparable](h hostmodel.Host[V], e event, value T) (hostmodel.Host[V], async.Reply[T]) {
	if e.failed() {
		return h.End(e.Request.Serial, hostmodel.Failed), async.Reply[T]{Generation: e.Request.Generation, Problem: unavailable}
	}
	return h.End(e.Request.Serial, hostmodel.Answered), async.Reply[T]{Generation: e.Request.Generation, Value: value}
}

const replies = "each request stays held, is answered or fails, in any order; its reply may then repeat any number of times"

func rowSuite() *spec.Suite[row, event, rowEffects] {
	s := spec.NewSuite(spec.Model[row, event, rowEffects]{
		Name: "hierarchy-row",
		Bounds: []string{
			fmt.Sprintf("one row, at most %d presses", rowPresses),
			replies,
			"effects of one event are performed without interruption",
		},
		Events: func(r row) ([]event, int) {
			events := arrivals(r.Host)
			if r.Presses == rowPresses {
				return events, 1
			}
			return append(events, event{Do: press}), 0
		},
		Apply: func(r row, e event) (row, rowEffects) {
			var effects rowEffects
			if e.Do == press {
				r.Presses++
				r.User = r.User.press(r.Host.Sent + 1)
				r.Component, effects = r.Component.Toggle()
				r.Host = r.Host.Perform(effects)
				return r, effects
			}
			var got async.Reply[int]
			r.Host, got = arrive(r.Host, e, e.Request.Serial)
			r.User = r.User.reply(e.Request.Serial, e.failed())
			r.Component, effects = r.Component.Reply(got)
			r.Host = r.Host.Perform(effects)
			return r, effects
		},
		Show: func(r row) string { return showRow(r.Host.Surface) },
	})
	type step = spec.Transition[row, event, rowEffects]

	s.Given("the row is collapsed and not loaded", func(r row) bool {
		return !r.Host.Surface.Expanded && !loadedRow(r)
	})
	s.Given("the row was never opened", func(r row) bool { return r.Presses == 0 })
	s.Given("the row shows the newest opening's children", func(r row) bool {
		return r.Host.Surface.Expanded && r.Host.Surface.Content.Loaded && r.User.Shown == r.Host.Sent
	})
	s.Given("the row is busy", func(r row) bool { return r.Host.Surface.Content.Busy })
	s.When("I press the row", func(_ row, e event) bool { return e.Do == press })
	s.When("an abandoned reply arrives", func(r row, e event) bool {
		return e.Do != press && !e.repeated() && e.Request.Serial != r.User.Wanted
	})
	s.When("the newest opening's reply arrives again", func(r row, e event) bool {
		return e.repeated() && e.Request.Serial == r.Host.Sent
	})
	s.When("an earlier opening's reply arrives again", func(r row, e event) bool {
		return e.repeated() && e.Request.Serial < r.Host.Sent
	})
	s.When("the awaited reply arrives", func(r row, e event) bool { return e.Do == answer && e.Request.Serial == r.User.Wanted })
	s.When("the awaited request fails", func(r row, e event) bool { return e.Do == fail && e.Request.Serial == r.User.Wanted })
	s.Then("the busy row is committed before the children are requested", func(t step) error {
		return busyThenFetch(t.Out, func(v rowView) bool { return v.Expanded && v.Content.Busy })
	})
	s.Then("the row is expanded and busy with no children", func(t step) error {
		return showsRow(t, rowView{Expanded: true, Content: async.Content[int]{Busy: true}})
	})
	s.Then("the row is collapsed", func(t step) error { return showsRow(t, rowView{}) })
	s.Then("the row awaits no request, held or ended", func(t step) error {
		for _, request := range t.After.Host.Requests[:t.After.Host.Sent] {
			if t.After.Component.Awaits(request.Generation) {
				return fmt.Errorf("the collapsed row would still take the reply to request %d (generation %d): collapsing must start a new generation", request.Serial, request.Generation)
			}
		}
		return nil
	})
	s.Then("the reply changes nothing and commits nothing", func(t step) error {
		if t.Before.Component != t.After.Component || len(t.Out) != 0 {
			return fmt.Errorf("the obsolete or repeated reply to request %d was taken: the row went from %s to %s with %d effect(s)",
				t.Event.Request.Serial, showRow(t.Before.Host.Surface), showRow(t.After.Host.Surface), len(t.Out))
		}
		return nil
	})
	s.Then("the row shows the children of that reply", func(t step) error {
		return showsRow(t, rowView{Expanded: true, Content: async.Content[int]{Loaded: true, Value: t.Event.Request.Serial}})
	})
	s.Then("the row shows the failure", func(t step) error {
		return showsRow(t, rowView{Expanded: true, Content: async.Content[int]{Problem: unavailable}})
	})
	s.Always("the surface always shows the row's own view", func(r row) error {
		if r.Host.Surface != r.Component.View() {
			return fmt.Errorf("the surface shows %s but the row's view is %s", showRow(r.Host.Surface), showRow(r.Component.View()))
		}
		return nil
	})
	s.Always("the row is always busy exactly while a wanted request is held", func(r row) error {
		return busyExactly(r.Host.Surface.Content.Busy, r.User.Wanted)
	})
	s.Always("the row always shows what its newest opening alone would show", func(r row) error {
		if got, want := r.Host.Surface, r.User.expects(); got != want {
			return fmt.Errorf("the surface shows %s; the presses and the newest opening's reply alone give %s", showRow(got), showRow(want))
		}
		return nil
	})
	return s
}

// loadedRow reports whether a collapsed row still holds its children.
func loadedRow(r row) bool {
	opened, _ := r.Component.Toggle()
	return opened.View().Content.Loaded
}

func showsRow(t spec.Transition[row, event, rowEffects], want rowView) error {
	if got := t.After.Host.Surface; got != want {
		return fmt.Errorf("the surface shows %s, not %s", showRow(got), showRow(want))
	}
	return nil
}

func showRow(v rowView) string {
	if !v.Expanded {
		return "collapsed"
	}
	return "expanded, " + showContent(v.Content, func(serial int) string { return fmt.Sprintf("children of request %d", serial) })
}

func showContent[T comparable](c async.Content[T], value func(T) string) string {
	switch {
	case c.Busy:
		return "busy"
	case c.Loaded:
		return value(c.Value)
	case c.Problem != "":
		return "failed: " + c.Problem
	}
	return "empty"
}

func busyThenFetch[V any](effects []async.Effect[V], busy func(V) bool) error {
	if len(effects) == 2 && effects[0].Kind == async.Commit && busy(effects[0].View) && effects[1].Kind == async.Fetch {
		return nil
	}
	var got []string
	for _, effect := range effects {
		got = append(got, map[async.EffectKind]string{async.Commit: "commit", async.Fetch: "request"}[effect.Kind])
	}
	return fmt.Errorf("the host was told to do %v, not commit the busy view and then send the request", got)
}

func busyExactly(busy bool, wanted int) error {
	if busy != (wanted != 0) {
		return fmt.Errorf("busy is %v but the request the user waits for is %d (0 means none)", busy, wanted)
	}
	return nil
}
