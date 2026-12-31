package async

import (
	"testing"

	"github.com/darrenoakey/uiproof/async/slotrule"
)

// The model checker never gets near the last generation, so the behaviour there
// is checked directly.
func TestNoLoadStartsWithoutANewGeneration(t *testing.T) {
	d := Disclosure[string]{slot: Slot[string]{phase: slotrule.Loading, generation: slotrule.MaxGeneration}, expanded: true}
	d, _ = d.Toggle()
	if d.Awaits(slotrule.MaxGeneration) {
		t.Fatal("collapsing at the last generation still awaits its reply")
	}
	d, effects := d.Toggle()
	if len(effects) != 1 || effects[0].Kind != Commit || effects[0].View.Content.Busy {
		t.Fatalf("opening without a generation left asked for %+v", effects)
	}
}
