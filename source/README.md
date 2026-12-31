# Source-bound JavaScript proofs

UIProof reads an application's own functions from an exact source tree or Git
commit, and executes the named functions under a declared document contract.
The explorer chooses the order of modelled presses, replies, failures, frames,
and timers within explicit bounds. It does not start a browser, test DOM or
application server.

From the module root with Node.js 26:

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

`explore.mjs` runs each order from a fresh modelled page. The application's own
promises and callbacks run in Node. A spec defines the finite host, events,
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

A consumer runs the copied checker on its own source with its matching
specification. The checker refuses a modified vendor copy. The public dialog
spec addresses `examples/dialog/app.js` in the selected example source tree;
a different application needs its own accurate specification and paths.

The generic `source/build.mjs` entry point supports an application that embeds
the proved JavaScript in a Go binary. It requires a committed source tree,
matching spec(s), already available build dependencies and an explicit new
output directory. It checks proofs and required negative controls before
attempting compilation of the same commit. This entry point is not a required
step of the standalone dialog example.

## What stays with browser tests

Physical presentation, layout/style, focus, real pointer/keyboard input,
accessibility announcements, the real server and network, and behaviours
outside the model need appropriate independent evidence. A successful
source proof does not establish those observations or automatically replace
existing browser tests.
