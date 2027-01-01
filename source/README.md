# Source-bound JavaScript proofs

UIProof reads an application's own functions from an exact source tree or Git
commit, and executes the named functions under a declared document contract.
The explorer chooses the order of modelled presses, replies, failures, frames,
and timers within explicit bounds. It does not start a browser, test DOM or
application server.

For the separate **producer reference and development checks**, from the module root with Node.js 26:

```sh
node source/prove.mjs source/examples/dialog.mjs --tree . --out dialog-proof.json --mutants
node --test source/source.test.mjs
```

Use a previously absent receipt path. Exit 0 means the declared claims held
(and requested negative controls were refused), 1 is a violation or missed
fault, and 2 is no verdict. A committed source can be selected with
`--repo DIR --commit FULL_COMMIT` instead of `--tree DIR`.

## How a proof is bound

`bind.mjs` reads the file from Git or the specified tree and cuts out each named
top-level declaration when the running code first needs it. The receipt records
the source identity, declaration locations and digests. Unknown names,
unsupported primitives and assignments outside stated boundaries refuse.
The checker is a bounded executable checker, not an unrestricted static
JavaScript proof system.

`explore.mjs` runs each order from a fresh modelled page. In the producer reference, the application's own
promises and callbacks run in Node. The qualified native consumer executes
the admitted committed-source obligations in its in-process Go runtime. A spec defines the finite host, events,
observations, bounds and required situations; observations must be independent
of the implementation's own guards. A violation includes a trace. Deliberate
faults are edits declared in the spec, never edits to the source on disk.

`primitives.mjs` and `contract.mjs` describe a deliberately small document
contract. `storage.mjs` and `storage.contract.mjs` model a limited localStorage
and IndexedDB contract. Unsupported operations refuse. The separate public
browser-host conformance lane checks particular primitive observations in
actual installed engines; it is not comprehensive browser coverage.

## Carrying a proof into another application

The vendor command copies the CLI and selected spec import closure from a
committed UIProof checkout and records its digest manifest. For example,
from the module root, with a previously absent output directory:

```sh
node source/vendor.mjs /absolute/path/to/new-kit examples/dialog.mjs
```

This vendor command is a producer/review-time operation; it is not a
consumer runtime dependency. It produces the exact source proof import closure
and `VENDORED.json`. The public dialog spec addresses `examples/dialog/app.js`;
a different application needs its own accurate specification and paths.

Commit the application source, reviewed kit and an enrollment pin that names
the exact vendored manifest digest, UIProof producer commit, qualification
identity, specification, scenario names and required fault names. Review and
verify the exact pin digest independently. See the
[qualified public example pin and source](../examples/dialog/native-fixture/README.md)
for an actual committed fixture.

The **consumer** runs the released native `uiproof-source` checker, with exact
Git commit and reviewed pin digest, not the copied Node CLI. The
[README native quickstart](../README.md#quickstart-prove-a-real-details-dialog-with-the-native-checker)
contains a complete binary/fixture verification example. The native checker
refuses mismatching source/specification identities and unsupported
obligations; it does not fall back to Node or a browser. A trusted consumer
gate also verifies the selected native executable and qualification manifest
and restricts the execution environment to the intended inputs and outputs.

The generic `source/build.mjs` is an older separate producer/reference entry
point for an application that embeds proved JavaScript in a Go binary.
It requires Node, a committed source tree, matching spec(s), already
available build dependencies and a new output directory. It is not required
by the native checker and is not the native consumer CI entry point.

## What stays with browser tests

Physical presentation, layout/style, focus, real pointer/keyboard input,
accessibility announcements, the real server and network, and behaviours
outside the model need appropriate independent evidence. A successful
source proof does not establish those observations or automatically replace
existing browser tests.
