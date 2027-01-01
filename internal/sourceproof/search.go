package sourceproof

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Event is one choice produced by the actual proof world. Handle is the
// engine-owned JavaScript event object, not a description to reimplement.
type Event struct {
	Label  string
	Handle any
}

// World is one fresh execution of a proof's real JavaScript world. The
// adapter must preserve JS object identity for handles/marks and call the
// actual proof callbacks, including its options/narrow and refusal checks.
type World interface {
	// Check calls w.check(event) and then w.refused(); nil means start.
	Check(event *Event) (wrong, refused string, err error)
	// Choices returns presses and queue choices in original source order,
	// including the proof's actual optional narrow() result.
	Choices() ([]Event, error)
	// Advance sets queue.owner and queue.turn, calls w.before(event), and
	// runs event.run() in Program.run, draining that realm's promise jobs
	// exactly as the producer checker does.
	Advance(event Event) error
	Mark() (any, error)
}

// SearchHost is the execution adapter, not an alternate app implementation.
// It executes the original JavaScript spec and shipped source; implementations
// without exact afterEvaluate and rejection semantics must refuse to prove.
type SearchHost interface {
	// Start runs world() under Program.run and returns a fresh world.
	Start() (World, error)
	// Idle advances the host turn to the actual unhandled-rejection boundary.
	Idle() error
	// SameMark compares marks using JavaScript strict equality, retaining
	// their original values rather than serializing/coercing them.
	SameMark(a, b any) (bool, error)
	ResetRejections() error
	// Rejections reports the same escaped reason messages as the source
	// checker, in order, as observed by the host's rejection tracker.
	Rejections() ([]string, error)
}

// SearchLimits matches the source checker: path budget and independent
// processor/clock deadline via Late. Any stops at the first counterexample;
// otherwise all shorter paths are searched to witness the shortest one.
type SearchLimits struct {
	MaxPaths int
	Late     func() bool
	Any      bool
}

type Violation struct {
	Because string   `json:"because"`
	Trace   []string `json:"trace"`
}

type SearchResult struct {
	Paths     int        `json:"paths"`
	Events    int        `json:"events"`
	States    int        `json:"states"`
	Longest   int        `json:"longest"`
	Violation *Violation `json:"violation,omitempty"`
}

type endedPath struct {
	world World
	last  any
	trace []string
}

type sourceSearch struct {
	ctx    context.Context
	host   SearchHost
	limits SearchLimits
	batch  int
	ended  []endedPath
	totals SearchResult
}

// Explore ports source/explore.mjs's search, not the app or browser. It
// deliberately does not merge states: each event order is replayed from a
// fresh world, just as in the producer's source checker.
func Explore(ctx context.Context, host SearchHost, limits SearchLimits) (SearchResult, error) {
	if limits.MaxPaths <= 0 || limits.Late == nil {
		return SearchResult{}, fmt.Errorf("invalid source proof search limits")
	}
	s := &sourceSearch{ctx: ctx, host: host, limits: limits, batch: 200}
	first, err := s.search(-1) // -1 is Infinity
	if err != nil {
		return s.totals, err
	}
	if first == nil || limits.Any {
		s.totals.Violation = first
		return s.totals, nil
	}
	s.batch = 1
	for limit := 1; ; limit++ {
		violation, err := s.search(limit)
		if err != nil {
			return s.totals, err
		}
		if violation != nil {
			s.totals.Violation = violation
			return s.totals, nil
		}
	}
}

func (s *sourceSearch) search(limit int) (*Violation, error) {
	s.ended = nil
	if err := s.host.ResetRejections(); err != nil {
		return nil, err
	}
	todo := [][]int{{}}
	for len(todo) != 0 {
		given := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		branches, violation, err := s.follow(given, limit)
		if err != nil || violation != nil {
			return violation, err
		}
		todo = append(todo, branches...)
	}
	return s.afterwards()
}

func (s *sourceSearch) follow(given []int, limit int) ([][]int, *Violation, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, nil, err
	}
	s.totals.Paths++
	if s.totals.Paths > s.limits.MaxPaths {
		return nil, nil, fmt.Errorf("more than %d paths", s.limits.MaxPaths)
	}
	if s.limits.Late() {
		return nil, nil, fmt.Errorf("out of time after %d paths", s.totals.Paths)
	}
	world, err := s.host.Start()
	if err != nil {
		return nil, nil, err
	}
	trace := []string{}
	var chosen []int
	var branches [][]int
	var event *Event
	for {
		if err := s.ctx.Err(); err != nil {
			return nil, nil, err
		}
		wrong, refused, err := world.Check(event)
		if err != nil {
			return nil, nil, err
		}
		if refused != "" {
			after := strings.Join(trace, ", ")
			if after == "" {
				after = "start"
			}
			return nil, nil, fmt.Errorf("%s (after: %s)", refused, after)
		}
		if wrong != "" {
			return nil, &Violation{Because: wrong, Trace: trace}, nil
		}
		if len(chosen) >= len(given) {
			s.totals.States++
		}
		next, err := world.Choices()
		if err != nil {
			return nil, nil, err
		}
		s.totals.Longest = max(s.totals.Longest, len(chosen))
		if len(next) == 0 || (limit >= 0 && len(chosen) >= limit) {
			last, err := world.Mark()
			if err != nil {
				return nil, nil, err
			}
			s.ended = append(s.ended, endedPath{world: world, last: last, trace: trace})
			if len(s.ended) >= s.batch {
				violation, err := s.afterwards()
				if err != nil || violation != nil {
					return nil, violation, err
				}
			}
			return branches, nil, nil
		}
		at := len(chosen)
		if at >= len(given) {
			for i := len(next) - 1; i > 0; i-- {
				branches = append(branches, append(slices.Clone(chosen), i))
			}
		}
		choice := 0
		if at < len(given) {
			choice = given[at]
		}
		if choice < 0 || choice >= len(next) {
			return nil, nil, fmt.Errorf("a path did not repeat itself")
		}
		selected := next[choice]
		event = &selected
		chosen = append(chosen, choice)
		trace = append(trace, event.Label)
		if err := world.Advance(*event); err != nil {
			return nil, nil, err
		}
		s.totals.Events++
	}
}

// afterwards witnesses that no work escaped the controlled source steps:
// actual marks are checked after the engine's idle boundary, before escaped
// Promise rejections are turned into violations.
func (s *sourceSearch) afterwards() (*Violation, error) {
	paths := s.ended
	s.ended = nil
	if err := s.host.Idle(); err != nil {
		return nil, err
	}
	for _, path := range paths {
		mark, err := path.world.Mark()
		if err != nil {
			return nil, err
		}
		same, err := s.host.SameMark(mark, path.last)
		if err != nil {
			return nil, err
		}
		if !same {
			return nil, fmt.Errorf("work went on outside the proof's control (after: %s)", strings.Join(path.trace, ", "))
		}
	}
	escaped, err := s.host.Rejections()
	if err != nil {
		return nil, err
	}
	if len(escaped) == 0 {
		return nil, nil
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("escaped rejection has no ended-path receipt")
	}
	return &Violation{
		Because: "a promise was rejected and nobody handled it: " + escaped[0],
		Trace:   paths[len(paths)-1].trace,
	}, nil
}
