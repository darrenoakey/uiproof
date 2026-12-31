package main

import (
	"strings"
	"testing"
)

// The adapter is not proved, so its wiring is checked by running it.
func TestObsoleteRepliesReachTheRunningComponentAndChangeNothing(t *testing.T) {
	var out strings.Builder
	script := "press\npress\nrelease 1\npress\nrelease 2\nopen task\nopen EGM\nrelease 3\nfail 4\n"
	if err := run(strings.NewReader(script), &out); err != nil {
		t.Fatal(err)
	}
	const busy = `<button aria-expanded="true" aria-busy="true">Activity</button><div class="hierarchy-body"><div role="status">Loading child activity…</div></div>`
	want := strings.Join([]string{
		"> press", "  commit  " + busy, "  request 1 for row children (generation 1) is held",
		"> press", `  commit  <button aria-expanded="false" aria-busy="false">Activity</button>`,
		"> release 1", "  (nothing committed)",
		"> press", "  commit  " + busy, "  request 2 for row children (generation 3) is held",
		"> release 2", `  commit  <button aria-expanded="true" aria-busy="false">Activity</button><div class="hierarchy-body"><div>row children from request 2</div></div>`,
		"> open task", `  commit  <section aria-label="task progress" aria-busy="true"><div role="status">Loading progress…</div></section>`, "  request 3 for task progress (generation 2) is held",
		"> open EGM", `  commit  <section aria-label="EGM progress" aria-busy="true"><div role="status">Loading progress…</div></section>`, "  request 4 for EGM progress (generation 4) is held",
		"> release 3", "  (nothing committed)",
		"> fail 4", `  commit  <section aria-label="EGM progress" aria-busy="false"><div role="alert">unavailable</div></section>`, "",
	}, "\n")
	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}
