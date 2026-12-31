package main

import (
	"fmt"

	"github.com/darrenoakey/uiproof/async"
	"github.com/darrenoakey/uiproof/async/hostmodel"
	"github.com/darrenoakey/uiproof/spec"
)

const panelSelections = 6

// The subjects a panel can show. The zero value is nothing selected.
const (
	task = "task"
	egm  = "EGM"
)

// progress is content that knows whose it is and which request brought it.
type progress struct {
	Subject string
	Serial  int
}

type panelView = async.PanelView[string, progress]
type panelEffects = []async.Effect[panelView]

type panel struct {
	Component  async.Panel[string, progress]
	Host       hostmodel.Host[panelView]
	Subjects   [hostmodel.Capacity + 1]string // what each request, by serial, asked for
	Wanted     int
	Selections int
}

func panelSuite() *spec.Suite[panel, event, panelEffects] {
	const open = "open "
	s := spec.NewSuite(spec.Model[panel, event, panelEffects]{
		Name: "progress-panel",
		Bounds: []string{
			fmt.Sprintf("two subjects, at most %d selections", panelSelections),
			replies,
			"effects of one event are performed without interruption",
			"one load per selection; the repeated polling of the real view is not modelled",
		},
		Events: func(p panel) ([]event, int) {
			events := arrivals(p.Host)
			if p.Selections == panelSelections {
				return events, 2
			}
			return append(events, event{Do: open + task}, event{Do: open + egm}), 0
		},
		Apply: func(p panel, e event) (panel, panelEffects) {
			var effects panelEffects
			if e.Request.Serial == 0 {
				subject, sent := e.Do[len(open):], p.Host.Sent
				p.Selections++
				p.Component, effects = p.Component.Select(subject)
				changed := p.Host.Surface.Selected != subject
				p.Host = p.Host.Perform(effects)
				if p.Host.Sent > sent {
					p.Wanted = p.Host.Sent
					p.Subjects[p.Wanted] = subject
				} else if changed {
					p.Wanted = 0
				}
				return p, effects
			}
			var got async.Reply[progress]
			p.Host, got = arrive(p.Host, e, progress{p.Subjects[e.Request.Serial], e.Request.Serial})
			p.Component, effects = p.Component.Reply(got)
			p.Host = p.Host.Perform(effects)
			if p.Wanted == e.Request.Serial {
				p.Wanted = 0
			}
			return p, effects
		},
		Show: func(p panel) string { return showPanel(p.Host.Surface) },
	})
	type step = spec.Transition[panel, event, panelEffects]

	s.Given("task progress is awaited", func(p panel) bool {
		return p.Host.Surface.Selected == task && p.Wanted != 0
	})
	s.Given("the panel is not showing EGM progress", func(p panel) bool { return p.Host.Surface.Selected != egm })
	s.When("I open the task progress", func(_ panel, e event) bool { return e.Do == open+task })
	s.When("I open the EGM progress", func(_ panel, e event) bool { return e.Do == open+egm })
	s.When("an abandoned reply arrives", func(p panel, e event) bool {
		return e.Request.Serial != 0 && !e.repeated() && e.Request.Serial != p.Wanted
	})
	s.When("any reply arrives again", func(_ panel, e event) bool { return e.repeated() })
	s.When("the awaited reply arrives", func(p panel, e event) bool {
		return e.Do == answer && e.Request.Serial == p.Wanted && p.Host.Surface.Selected == egm
	})
	s.Then("the reply changes nothing and commits nothing", func(t step) error {
		if t.Before.Component != t.After.Component || len(t.Out) != 0 {
			return fmt.Errorf("the obsolete or repeated reply to request %d was taken: the panel went from %s to %s",
				t.Event.Request.Serial, showPanel(t.Before.Host.Surface), showPanel(t.After.Host.Surface))
		}
		return nil
	})
	s.Then("the busy panel is committed before the progress is requested", func(t step) error {
		return busyThenFetch(t.Out, func(v panelView) bool { return v.Selected == egm && v.Content.Busy })
	})
	s.Then("the panel shows the EGM progress of that reply", func(t step) error {
		want := panelView{Selected: egm, Content: async.Content[progress]{Loaded: true, Value: progress{egm, t.Event.Request.Serial}}}
		if got := t.After.Host.Surface; got != want {
			return fmt.Errorf("the surface shows %s, not %s", showPanel(got), showPanel(want))
		}
		return nil
	})
	s.Always("content on show always belongs to the selected subject", func(p panel) error {
		if v := p.Host.Surface; v.Content.Loaded && v.Content.Value.Subject != v.Selected {
			return fmt.Errorf("%s is selected but %s progress is on show", v.Selected, v.Content.Value.Subject)
		}
		return nil
	})
	s.Always("the panel is always busy exactly while a wanted request is held", func(p panel) error {
		return busyExactly(p.Host.Surface.Content.Busy, p.Wanted)
	})
	return s
}

func showPanel(v panelView) string {
	if v.Selected == "" {
		return "nothing selected"
	}
	return v.Selected + " selected, " + showContent(v.Content, func(p progress) string {
		return fmt.Sprintf("%s progress of request %d", p.Subject, p.Serial)
	})
}
