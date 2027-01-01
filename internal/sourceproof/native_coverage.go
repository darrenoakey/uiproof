package sourceproof

import (
	"sort"
	"strings"
	"unicode/utf8"

	quickjs "github.com/darrenoakey/uiproof-quickjs"
)

type spanKey struct {
	File, Kind                             string
	ScriptID, FunctionID, Slot             int
	FunctionStart, FunctionEnd, Start, End int
}

type nativeCoverage struct {
	text       map[string]string
	events     map[spanKey]uint64
	incomplete bool
}

func newNativeCoverage() *nativeCoverage {
	return &nativeCoverage{text: map[string]string{}, events: map[spanKey]uint64{}}
}
func keyFor(e quickjs.ExecutionSpan) spanKey {
	return spanKey{e.Name, e.Kind, e.ScriptID, e.FunctionID, e.Slot, e.FunctionStart, e.FunctionEnd, e.Start, e.End}
}

func (c *nativeCoverage) check(e quickjs.ExecutionSpan) bool {
	if e.Kind == "unknown" && e.Name == "" {
		c.incomplete = true
		return false
	}
	if !strings.HasPrefix(e.Name, "bound:") {
		return false
	}
	if previous, ok := c.text[e.Name]; ok {
		if previous != e.Text {
			c.incomplete = true
			return false
		}
	} else {
		if !utf8.ValidString(e.Text) {
			c.incomplete = true
			return false
		}
		c.text[e.Name] = e.Text
	}
	switch e.Kind {
	case "function", "branch", "finally", "continuation", "statement", "statement-block", "branch-raw":
	default:
		c.incomplete = true
	}
	if e.ScriptID <= 0 || e.FunctionID <= 0 || e.Slot < 0 || e.Kind == "unknown" || e.Start < 0 || (e.Kind != "continuation" && e.End <= e.Start) || (e.Kind == "continuation" && e.End != e.Start) || e.End > len(e.Text) ||
		e.FunctionStart < 0 || e.FunctionEnd <= e.FunctionStart || e.FunctionEnd > len(e.Text) || e.Start < e.FunctionStart || e.End > e.FunctionEnd {
		c.incomplete = true
	}
	for _, offset := range []int{e.Start, e.End, e.FunctionStart, e.FunctionEnd} {
		if offset < 0 || offset > len(e.Text) || (offset < len(e.Text) && !utf8.RuneStart(e.Text[offset])) {
			c.incomplete = true
		}
	}
	return true
}

func (c *nativeCoverage) observe(e quickjs.ExecutionSpan) {
	if c.check(e) {
		k := keyFor(e)
		if c.events[k] == ^uint64(0) {
			c.incomplete = true
			return
		}
		c.events[k]++
	}
}

// finish combines actual observed VM instructions with exact compiler
// ranges, including zero-hit entries. There is no line-based approximation.
// Full V8-equivalent coverage must not be claimed until producer conformance
// verifies the catalog accounts for every relevant branch/function shape.
func (c *nativeCoverage) finish(catalog []quickjs.ExecutionSpan) ([]NativeCoverageRange, bool) {
	keys := map[spanKey]bool{}
	for _, e := range catalog {
		if c.check(e) {
			if keys[keyFor(e)] {
				c.incomplete = true
			}
			keys[keyFor(e)] = true
		}
	}
	for key := range c.events {
		if !keys[key] {
			c.incomplete = true
			keys[key] = true
		}
	}
	out := make([]NativeCoverageRange, 0, len(keys))
	for key := range keys {
		out = append(out, NativeCoverageRange{File: key.File, Kind: key.Kind, ScriptID: key.ScriptID, FunctionID: key.FunctionID, Slot: key.Slot,
			FunctionStart: key.FunctionStart, FunctionEnd: key.FunctionEnd,
			Start: key.Start, End: key.End, Count: c.events[key]})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.ScriptID != b.ScriptID {
			return a.ScriptID < b.ScriptID
		}
		if a.FunctionID != b.FunctionID {
			return a.FunctionID < b.FunctionID
		}
		if a.Slot != b.Slot {
			return a.Slot < b.Slot
		}
		if a.FunctionStart != b.FunctionStart {
			return a.FunctionStart < b.FunctionStart
		}
		if a.FunctionEnd != b.FunctionEnd {
			return a.FunctionEnd < b.FunctionEnd
		}
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.End != b.End {
			return a.End < b.End
		}
		return a.Kind < b.Kind
	})
	// Until the new engine's complete catalog is independently proven
	// against producer oracles, no absence of observed errors can establish
	// completeness. This flag prevents accidental receipt promotion.
	const fullCatalogConformanceVerified = false
	return out, c.incomplete || !fullCatalogConformanceVerified
}
