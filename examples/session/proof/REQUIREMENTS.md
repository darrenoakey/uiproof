# Reopening the same row

Derived from what a person can observe, before looking at the component. It names
no generation, token or cancellation: those are ways to meet it.

An *opening* is one press that expands the row and needs its children. Each
opening sends one request. Two openings of one row ask for the same resource, so
their replies differ only in which opening asked, and they may carry different
children because the data changed in between.

REOPEN-1 (which reply counts): The person is waiting for the newest opening.
Closing the row ends the wait of the opening it closes, for good. So only the
newest opening's first reply, arriving while the row is still open on it, may
have an effect. The row's identity is the same for all openings, so it cannot
decide this.

REOPEN-2 (non-interference): Take away every other reply from any history, late
or repeated, answered or failed. What the row shows at each point must not
change. It is enough, and checked directly, that each such reply leaves the
component unchanged and commits nothing.

REOPEN-3 (repeats): A network or a host may deliver a reply more than once. The
first delivery has already done everything, so later ones fall under REOPEN-2,
even if the row has been closed and reopened since.

REOPEN-4 (progress): REOPEN-2 alone is satisfied by a row that ignores every
reply, or that draws nothing. So the newest opening's reply must show that
opening's own children, and opening must show the busy row.

The proof keeps its own account of what the person expects (`user` in `row.go`)
from presses and reply arrivals only, and compares the surface with it in every
reachable state. Children are the number of the request that brought them, so
content from the wrong opening is always visible as wrong.
