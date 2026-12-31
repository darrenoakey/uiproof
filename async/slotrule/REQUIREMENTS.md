# Slot rules

SLOT-BEGIN: A load starts only when nothing is awaited and nothing is ready, and
it always gets a newer generation. When no newer generation is left, no load
starts. A refused start changes nothing.

SLOT-RESET: Resetting always leaves the slot idle, under a newer generation
unless none is left.

SLOT-COLLAPSE: Hiding a slot keeps content that is ready. Anything else becomes
idle under a newer generation unless none is left, so an awaited reply is
abandoned.

SLOT-SETTLE: A reply lands exactly when the slot is loading and the reply carries
the slot's generation. A reply that does not land changes nothing. One that lands
leaves the slot ready, or failed when the reply is a failure.

Not covered here: that callers pass the right values and act on the answer, and
any sequence of calls. The UIProof scenarios cover those within their bounds.
