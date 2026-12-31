// Package slotrule holds the scalar rules of an asynchronous UI slot: when a
// load may start, what ends it, and which reply may land. Every function is
// total and loop free, so GoProof can prove its contract for every input.
package slotrule

// Phase is what a slot is doing. The zero value is Idle.
type Phase int

// The phases of a slot.
const (
	Idle    Phase = 0 // nothing loaded and nothing awaited
	Loading Phase = 1 // one request is awaited
	Ready   Phase = 2 // the awaited request succeeded
	Failed  Phase = 3 // the awaited request failed
)

// MaxGeneration is the last generation a slot can reach.
const MaxGeneration = 9223372036854775807

// Begin starts a load under a new generation. It refuses while one is awaited,
// when the slot is ready, and when no new generation is left.
//
// goproof:obligation SLOT-BEGIN
// @ ensures started ==> next == Loading && nextGeneration > generation
// @ ensures started ==> phase == Idle || phase == Failed
// @ ensures !started ==> next == phase && nextGeneration == generation
// @ ensures (phase == Idle || phase == Failed) && generation < MaxGeneration ==> started
func Begin(phase Phase, generation int64) (next Phase, nextGeneration int64, started bool) {
	if phase != Idle && phase != Failed {
		return phase, generation, false
	}
	if generation == MaxGeneration {
		return phase, generation, false
	}
	return Loading, generation + 1, true
}

// Reset forgets the slot's content and abandons any awaited request.
//
// goproof:obligation SLOT-RESET
// @ ensures next == Idle
// @ ensures nextGeneration >= generation
// @ ensures generation < MaxGeneration ==> nextGeneration > generation
func Reset(phase Phase, generation int64) (next Phase, nextGeneration int64) {
	if generation == MaxGeneration {
		return Idle, generation
	}
	return Idle, generation + 1
}

// Collapse is what hiding a slot does: ready content is kept, anything else is
// abandoned under a new generation.
//
// goproof:obligation SLOT-COLLAPSE
// @ ensures phase == Ready ==> next == Ready && nextGeneration == generation
// @ ensures phase != Ready ==> next == Idle
// @ ensures phase != Ready && generation < MaxGeneration ==> nextGeneration > generation
// @ ensures nextGeneration >= generation
func Collapse(phase Phase, generation int64) (next Phase, nextGeneration int64) {
	if phase == Ready {
		return phase, generation
	}
	if generation == MaxGeneration {
		return Idle, generation
	}
	return Idle, generation + 1
}

// Settle decides whether a reply lands. Only the awaited generation may.
//
// goproof:obligation SLOT-SETTLE
// @ ensures accepted ==> phase == Loading && reply == generation
// @ ensures phase == Loading && reply == generation ==> accepted
// @ ensures !accepted ==> next == phase
// @ ensures accepted && failed ==> next == Failed
// @ ensures accepted && !failed ==> next == Ready
func Settle(phase Phase, generation, reply int64, failed bool) (next Phase, accepted bool) {
	if phase != Loading || reply != generation {
		return phase, false
	}
	if failed {
		return Failed, true
	}
	return Ready, true
}
