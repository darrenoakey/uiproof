package sourceproof

// Copyright 2017 the V8 project authors. All rights reserved.
// Coverage transformation adapted from the V8 project authors'
// BSD-style licensed debug-coverage.cc (Node v24.24.0 / V8 13.6.233.17-node.66).
// The original V8 license is retained in third_party/licenses/V8-LICENSE.
// Reference SHA-256 d8203792b7995fa1d75eed96625ce4cefb7a621ec1566e56a0fa5ad11d746ae0.
// Producer coverage reporting follows the exact branch/continuation block
// projection of Node24.24.0's V8 13.6.233.17-node.66. The algorithm is based
// on the public BSD-licensed V8 debug coverage processing and preserves raw
// native execution observations separately. It is not proof certification.
import (
	"fmt"
	"sort"
)

type coverageBlock struct {
	start, end int
	count      uint64
}
type coverageFunction struct {
	coverageBlock
	id     int
	blocks []coverageBlock
	entry  bool
}

func orderBlocks(b []coverageBlock) {
	sort.SliceStable(b, func(i, j int) bool {
		if b[i].start != b[j].start {
			return b[i].start < b[j].start
		}
		return b[i].end > b[j].end
	})
}

// walkBlocks mirrors the producer's in-place pass over a sorted implicit
// nesting tree. Deleted ranges do not become the following range's parent.
func walkBlocks(fn coverageBlock, b []coverageBlock, visit func(index int, current *coverageBlock, next *coverageBlock, parent coverageBlock, top bool) bool) []coverageBlock {
	stack := []coverageBlock{fn}
	out := make([]coverageBlock, 0, len(b))
	for i := range b {
		cur := &b[i]
		for len(stack) > 1 && stack[len(stack)-1].end <= cur.start {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1]
		var next *coverageBlock
		if i+1 < len(b) && b[i+1].start < parent.end {
			next = &b[i+1]
		}
		if visit(i, cur, next, parent, len(stack) == 1) {
			continue
		}
		out = append(out, *cur)
		stack = append(stack, *cur)
	}
	return out
}

func projectProducerBlocks(fn coverageBlock, b []coverageBlock) []coverageBlock {
	orderBlocks(b)
	// An aliased singleton must not expand into its adjacent full range.
	b = walkBlocks(fn, b, func(i int, c, n *coverageBlock, p coverageBlock, top bool) bool {
		return i > 0 && c.end < 0 && b[i-1].start == c.start && b[i-1].end >= 0
	})
	// Position singletons end at the next sibling range or parent end,
	// excluding only the last top-level closing brace as the producer does.
	b = walkBlocks(fn, b, func(i int, c, n *coverageBlock, p coverageBlock, top bool) bool {
		if c.end >= 0 {
			return false
		}
		if c.start >= fn.end {
			return true
		}
		if n != nil {
			c.end = n.start
		} else if top {
			c.end = p.end - 1
		} else {
			c.end = p.end
		}
		return false
	})
	mergeConsecutive := func(b []coverageBlock) []coverageBlock {
		return walkBlocks(fn, b, func(i int, c, n *coverageBlock, p coverageBlock, top bool) bool {
			if n != nil && n.start == c.end && n.count == c.count {
				n.start = c.start
				return true
			}
			return false
		})
	}
	b = mergeConsecutive(b)
	orderBlocks(b)
	// Duplicate full ranges use the maximum actual counter.
	b = walkBlocks(fn, b, func(i int, c, n *coverageBlock, p coverageBlock, top bool) bool {
		if i+1 < len(b) && c.start == b[i+1].start && c.end == b[i+1].end {
			b[i+1].count = max(b[i+1].count, c.count)
			return true
		}
		return false
	})
	b = walkBlocks(fn, b, func(i int, c, n *coverageBlock, p coverageBlock, top bool) bool { return c.count == p.count })
	b = mergeConsecutive(b)
	b = walkBlocks(fn, b, func(i int, c, n *coverageBlock, p coverageBlock, top bool) bool { return c.count == 0 && p.count == 0 })
	b = walkBlocks(fn, b, func(i int, c, n *coverageBlock, p coverageBlock, top bool) bool { return c.start >= c.end })
	return b
}

func producerCoverageMask(text string, size int, ranges []NativeCoverageRange) ([]bool, error) {
	type functionKey struct{ start, end, id int }
	functions := map[functionKey]*coverageFunction{}
	get := func(k functionKey) *coverageFunction {
		if functions[k] == nil {
			functions[k] = &coverageFunction{coverageBlock: coverageBlock{start: k.start, end: k.end}, id: k.id}
		}
		return functions[k]
	}
	seenSlots := map[[2]int]bool{}
	functionRanges := map[int][2]int{}
	scriptID := 0
	for _, r := range ranges {
		if r.ScriptID <= 0 || r.FunctionID <= 0 || r.Slot < 0 {
			return nil, fmt.Errorf("missing actual compiled coverage slot identity")
		}
		if scriptID == 0 {
			scriptID = r.ScriptID
		}
		if r.ScriptID != scriptID {
			return nil, fmt.Errorf("mixed compiled scripts in coverage projection")
		}
		identity := [2]int{r.FunctionID, r.Slot}
		if seenSlots[identity] {
			return nil, fmt.Errorf("duplicate compiled coverage slot")
		}
		seenSlots[identity] = true
		switch r.Kind {
		case "function", "branch", "finally", "continuation", "statement", "statement-block", "branch-raw":
		default:
			return nil, fmt.Errorf("unsupported native coverage kind %q", r.Kind)
		}
		if r.Kind != "continuation" && r.End <= r.Start {
			return nil, fmt.Errorf("unavailable exact coverage range")
		}
		if r.Kind == "continuation" && r.End != r.Start {
			return nil, fmt.Errorf("invalid exact continuation position")
		}
		fs, err := utf16offset(text, r.FunctionStart)
		if err != nil {
			return nil, err
		}
		fe, err := utf16offset(text, r.FunctionEnd)
		if err != nil {
			return nil, err
		}
		if fs < 0 || fe <= fs || fe > utf16len(text) {
			return nil, fmt.Errorf("invalid compiled function range")
		}
		fr := [2]int{fs, fe}
		if previous, exists := functionRanges[r.FunctionID]; exists && previous != fr {
			return nil, fmt.Errorf("conflicting compiled function identity")
		}
		functionRanges[r.FunctionID] = fr
		fn := get(functionKey{fs, fe, r.FunctionID})
		if r.Kind == "function" {
			if fn.entry || r.Start != r.FunctionStart || r.End != r.FunctionEnd {
				return nil, fmt.Errorf("missing or conflicting function entry marker")
			}
			fn.entry = true
			fn.count = r.Count
			continue
		}
		if r.Kind != "branch" && r.Kind != "finally" && r.Kind != "continuation" {
			continue
		} // raw statement observations are retained, not V8 block ranges
		start, err := utf16offset(text, r.Start)
		if err != nil {
			return nil, err
		}
		end := -1
		if r.Kind != "continuation" {
			end, err = utf16offset(text, r.End)
			if err != nil {
				return nil, err
			}
		}
		if start < fs || start > fe || (end >= 0 && (end <= start || end > fe)) {
			return nil, fmt.Errorf("coverage block outside its function")
		}
		fn.blocks = append(fn.blocks, coverageBlock{start: start, end: end, count: r.Count})
	}
	order := make([]*coverageFunction, 0, len(functions))
	for _, f := range functions {
		if !f.entry {
			return nil, fmt.Errorf("missing actual function entry counter")
		}
		if err := validateCoverageBlocks(f.coverageBlock, f.blocks, true); err != nil {
			return nil, err
		}
		order = append(order, f)
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].start != order[j].start {
			return order[i].start < order[j].start
		}
		if order[i].end != order[j].end {
			return order[i].end > order[j].end
		}
		return order[i].id < order[j].id
	})
	// Compiled function ranges may be nested, identical or disjoint,
	// never crossing. Reject malformed catalogs before a mask is filled.
	functionStack := []coverageBlock{}
	for _, f := range order {
		for len(functionStack) > 0 && functionStack[len(functionStack)-1].end <= f.start {
			functionStack = functionStack[:len(functionStack)-1]
		}
		if len(functionStack) > 0 && f.end > functionStack[len(functionStack)-1].end {
			return nil, fmt.Errorf("crossing compiled function ranges")
		}
		functionStack = append(functionStack, f.coverageBlock)
	}
	mask := make([]bool, size)
	fill := func(b coverageBlock) {
		for at := max(0, b.start); at < min(size, b.end); at++ {
			mask[at] = b.count != 0
		}
	}
	for _, f := range order {
		fill(f.coverageBlock)
		projected := projectProducerBlocks(f.coverageBlock, f.blocks)
		if err := validateCoverageBlocks(f.coverageBlock, projected, false); err != nil {
			return nil, err
		}
		for _, b := range projected {
			fill(b)
		}
	}
	return mask, nil
}

// V8 accepts laminar nested or duplicate full ranges, plus exact position
// singletons prior to projection. A crossing compiler range is not evidence.
func validateCoverageBlocks(fn coverageBlock, blocks []coverageBlock, singleton bool) error {
	ordered := append([]coverageBlock(nil), blocks...)
	orderBlocks(ordered)
	stack := []coverageBlock{fn}
	for _, b := range ordered {
		if b.start < fn.start || b.start > fn.end {
			return fmt.Errorf("coverage range begins outside function")
		}
		if b.end < 0 {
			if !singleton || b.end != -1 {
				return fmt.Errorf("unexpected coverage singleton")
			}
			continue
		}
		if b.end <= b.start || b.end > fn.end {
			return fmt.Errorf("coverage range ends outside function")
		}
		for len(stack) > 1 && stack[len(stack)-1].end <= b.start {
			stack = stack[:len(stack)-1]
		}
		if b.end > stack[len(stack)-1].end {
			return fmt.Errorf("crossing coverage blocks")
		}
		stack = append(stack, b)
	}
	return nil
}
