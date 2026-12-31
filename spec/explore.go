package spec

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

type edge[E comparable, O any] struct {
	event E
	out   O
	to    int
}

type origin struct{ from, edge int }

// graph is every state the model can reach, in breadth-first order.
type graph[S, E comparable, O any] struct {
	states []S
	edges  [][]edge[E, O]
	parent []origin
}

// Prove checks every scenario against every reachable path. maxStates and the
// context are limits: reaching either gives no verdict instead of a partial one.
func (s *Suite[S, E, O]) Prove(ctx context.Context, maxStates int) (report Report) {
	report = Report{Schema: Schema, Suite: s.model.Name, Bounds: s.model.Bounds, Results: []Result{}}
	defer func() {
		if r := recover(); r != nil {
			report.Problem = fmt.Sprintf("panic in the model or a clause: %v", r)
		}
	}()
	if len(s.problems) > 0 {
		report.Problem = strings.Join(s.problems, "; ")
		return report
	}
	g, err := s.explore(ctx, maxStates, &report)
	if err != nil {
		report.Problem = err.Error()
		return report
	}
	for _, feature := range s.features {
		for _, scenario := range feature.Scenarios {
			result := s.check(ctx, g, scenario)
			result.File, result.FileSHA256, result.Scenario, result.Line = feature.File, feature.sha, scenario.Name, scenario.Line
			report.Results = append(report.Results, result)
		}
	}
	// An unbound step usually leaves its clause unused. Report the step, which
	// already refuses the suite, rather than the consequence.
	if slices.ContainsFunc(report.Results, func(r Result) bool { return r.Status == Invalid }) {
		return report
	}
	var unused []string
	for _, byText := range s.clauses {
		for text, c := range byText {
			if !c.used {
				unused = append(unused, fmt.Sprintf("%s: %s %q", c.source, c.role, text))
			}
		}
	}
	if len(unused) > 0 {
		slices.Sort(unused)
		report.Problem = "clauses no scenario uses: " + strings.Join(unused, "; ")
	}
	return report
}

func (s *Suite[S, E, O]) explore(ctx context.Context, maxStates int, report *Report) (*graph[S, E, O], error) {
	g := &graph[S, E, O]{states: []S{s.model.Initial}, parent: []origin{{-1, -1}}}
	index, depth := map[S]int{s.model.Initial: 0}, []int{0}
	for at := 0; at < len(g.states); at++ {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("stopped after %d states: %w", len(g.states), err)
		}
		state := g.states[at]
		events, suppressed := s.model.Events(state)
		report.Suppressed += suppressed
		edges := make([]edge[E, O], 0, len(events))
		for i, event := range events {
			next, out := s.model.Apply(state, event)
			again, outAgain := s.model.Apply(state, event)
			if next != again || !reflect.DeepEqual(out, outAgain) {
				return nil, fmt.Errorf("the model is not a function: %v gave two results from one state", event)
			}
			to, seen := index[next]
			if !seen {
				if len(g.states) >= maxStates {
					return nil, fmt.Errorf("more than %d states: the model is not covered", maxStates)
				}
				to = len(g.states)
				index[next] = to
				g.states = append(g.states, next)
				g.parent = append(g.parent, origin{at, i})
				depth = append(depth, depth[at]+1)
			}
			edges = append(edges, edge[E, O]{event, out, to})
		}
		g.edges = append(g.edges, edges)
		report.Transitions += len(edges)
		report.Depth = max(report.Depth, depth[at])
	}
	report.States = len(g.states)
	return g, nil
}

type bound[S, E comparable, O any] struct {
	step Step
	*clause[S, E, O]
}

type stage[S, E comparable, O any] struct {
	givens []bound[S, E, O]
	when   bound[S, E, O]
	thens  []bound[S, E, O]
}

// resolve binds every step. A step without a clause is an error, not a skip.
func (s *Suite[S, E, O]) resolve(scenario Scenario) (stages []stage[S, E, O], always []bound[S, E, O], err error) {
	blocks, err := scenario.blocks()
	if err != nil {
		return nil, nil, err
	}
	var missing []string
	find := func(step Step) bound[S, E, O] {
		c := s.clauses[step.Role][step.Text]
		if c == nil {
			missing = append(missing, fmt.Sprintf("line %d: no clause is bound to %s %q", step.Line, step.Role, step.Text))
			return bound[S, E, O]{}
		}
		c.used = true
		return bound[S, E, O]{step, c}
	}
	for _, b := range blocks {
		var st stage[S, E, O]
		for _, step := range b.givens {
			st.givens = append(st.givens, find(step))
		}
		st.when = find(b.when)
		for _, step := range b.thens {
			if then := find(step); then.clause != nil && then.always != nil {
				always = append(always, then)
			} else {
				st.thens = append(st.thens, then)
			}
		}
		stages = append(stages, st)
	}
	if len(missing) > 0 {
		return nil, nil, fmt.Errorf("%s", strings.Join(missing, "; "))
	}
	return stages, always, nil
}

func (st stage[S, E, O]) matches(before S, event E) bool {
	for _, given := range st.givens {
		if !given.given(before) {
			return false
		}
	}
	return st.when.when(before, event)
}

// check walks every pair of a state and the number of Whens already matched.
// An event that matches the next When may also be passed over, so the claim
// covers every choice and every interleaving. The walk is breadth first, so the
// first violation has the fewest events.
func (s *Suite[S, E, O]) check(ctx context.Context, g *graph[S, E, O], scenario Scenario) Result {
	stages, always, err := s.resolve(scenario)
	if err != nil {
		return Result{Status: Invalid, Detail: err.Error()}
	}
	var worst *Violation
	keep := func(v *Violation) {
		if worst == nil || len(v.Trace) < len(worst.Trace) {
			worst = v
		}
	}
	for at := 0; at < len(g.states) && worst == nil; at++ {
		for _, then := range always {
			if err := then.always(g.states[at]); err != nil {
				keep(s.violation(g, then, err, g.path(at)))
				break
			}
		}
	}

	type node struct{ state, stage int }
	nodes, parent := []node{{0, 0}}, []origin{{-1, -1}}
	seen := map[node]bool{{0, 0}: true}
	reached, witnesses := 0, 0
	add := func(n node, from origin) {
		if !seen[n] {
			seen[n] = true
			nodes, parent = append(nodes, n), append(parent, from)
		}
	}
walk:
	for at := 0; at < len(nodes); at++ {
		if ctx.Err() != nil {
			return Result{Status: Unknown, Detail: ctx.Err().Error()}
		}
		n := nodes[at]
		for i, e := range g.edges[n.state] {
			add(node{e.to, n.stage}, origin{at, i})
			st, before := stages[n.stage], g.states[n.state]
			if !st.matches(before, e.event) {
				continue
			}
			reached = max(reached, n.stage+1)
			for _, then := range st.thens {
				if err := then.then(Transition[S, E, O]{before, e.event, e.out, g.states[e.to]}); err != nil {
					path := []origin{{n.state, i}}
					for k := at; parent[k].from >= 0; k = parent[k].from {
						path = append(path, origin{nodes[parent[k].from].state, parent[k].edge})
					}
					slices.Reverse(path)
					keep(s.violation(g, then, err, path))
					break walk
				}
			}
			if n.stage+1 == len(stages) {
				witnesses++
			} else {
				add(node{e.to, n.stage + 1}, origin{at, i})
			}
		}
	}
	switch {
	case worst != nil:
		return Result{Status: Violated, Violation: worst, Witnesses: witnesses}
	case witnesses == 0:
		return Result{Status: Invalid, Detail: fmt.Sprintf("vacuous: no path gets to line %d, %q", stages[reached].when.step.Line, stages[reached].when.step.Text)}
	}
	return Result{Status: Proved, Witnesses: witnesses}
}

// path returns the edges from the start to a state.
func (g *graph[S, E, O]) path(state int) (path []origin) {
	for g.parent[state].from >= 0 {
		path = append(path, g.parent[state])
		state = g.parent[state].from
	}
	slices.Reverse(path)
	return path
}

func (s *Suite[S, E, O]) violation(g *graph[S, E, O], then bound[S, E, O], reason error, path []origin) *Violation {
	v := &Violation{Step: then.step, Clause: then.source, Reason: reason.Error(), Start: s.model.Show(g.states[0]), Trace: []TraceStep{}}
	for _, at := range path {
		e := g.edges[at.from][at.edge]
		v.Trace = append(v.Trace, TraceStep{Event: fmt.Sprint(e.event), Surface: s.model.Show(g.states[e.to])})
	}
	return v
}
