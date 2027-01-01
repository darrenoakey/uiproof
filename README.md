# UIProof

**Check user-interface behaviour across event orders, not just one scripted path.**

UIProof is an experimental, bounded UI proof and build-gate toolkit. Describe
what a user should observe, then check the reachable orders of presses, replies,
failures and other events under explicit modelling bounds. A violation includes
a trace. A limit, unsupported operation or unbound assertion is not a pass.

Two complementary paths are included:

- **Source proof (JavaScript):** execute the application's own named
  JavaScript functions from a source snapshot under a small checked document
  contract. No browser or application server is needed.
- **Go transition proof and build gate:** verify scalar transition rules with
  a pinned GoProof checker, explore Given/When/Then scenarios over shared
  transition code, and compile the example only if the checks succeed.

## Native committed-source checker

The native verifier executes actual reviewed source proof modules and the
application's committed JavaScript in an in-process pure-Go ECMAScript
engine. Consumers need Go 1.27 (for source builds) and Git, or a reviewed
native binary; no Node, Deno, Bun, Playwright or browser executable is used.
Qualified committed-source releases embed an independently reviewed semantic
qualification manifest and require the exact matching externally verified
proof pin. Developer builds and developer partition modes remain explicitly
no verdict. Applications must independently verify the actual native binary
and its qualification identity before admitting a signed gate result.

A normal committed application proof pin can be checked with:

```sh
CGO_ENABLED=0 go build -trimpath ./cmd/uiproof-source
./uiproof-source --repo /path/to/application --commit <full-commit> \
  --pin tools/ci/uiproof.pin.json --pin-sha256 <verified-pin-sha256> \
  --proof <enrolled-proof-name> --out new-receipt.json --mutants
```

The candidate engine's normal module is pinned without a local replacement:
[UIProof QuickJS v0.1.0-uiproof.1](https://github.com/darrenoakey/uiproof-quickjs/tree/v0.1.0-uiproof.1).
The exact public module checksum was independently verified using the normal
Go module proxy and checksum database. This is a development dependency, not
a passing-verifier release.

## Producer-only Details dialog reference

The following original working-tree example is the separate UIProof producer
reference; it requires Node.js 26 and Git and does not start a browser or need
GoProof. This is not a consumer checker dependency.

```sh
git clone https://github.com/darrenoakey/uiproof.git
cd uiproof
node source/prove.mjs source/examples/dialog.mjs --tree . --out dialog-proof.json --mutants
```

Use a new receipt filename each time. The included demo has two Details
buttons: each must show its own name and size, selecting another item must
replace the visible content, and Close must hide the dialog. The checker
explores the stated orders of up to four presses and must refuse all seven
deliberately faulty versions. Open [examples/dialog/index.html](examples/dialog/index.html)
to try it manually. See the [source proof guide](source/README.md).

To bind a proof to a committed source tree instead, replace `--tree .` with
`--repo . --commit "$(git rev-parse HEAD)"`.

## Try the Go session model

Requires Go 1.27.1 on macOS ARM64 for the currently pinned scalar checker.
Run from the cloned module directory. Setup downloads the separately released
checker once and verifies its exact binary digest; the checker is not bundled.

```sh
mkdir -p out
go build -o out/uiproof ./cmd/uiproof
out/uiproof setup
out/uiproof build examples/session/uiproof.json
printf 'press\npress\nrelease 1\n' | out/session
out/uiproof mutants examples/session/uiproof.json
```

A deliberately faulty build is refused:

```sh
out/uiproof build examples/session/uiproof.json obsolete-reply-reopens
```

The CLI returns 0 for success, 1 for a violation, 2 for no verdict. A
refused build does not leave a runnable candidate binary. The example models
opening, collapsing, reopening, first load, failure, late and repeated
replies. It is a standalone synthetic example, not evidence about a separate
application's production browser integration.

## How it fits together

| Part | Role |
|---|---|
| `async/slotrule` | Small scalar transition rules checked by GoProof |
| `async` | Pure slot, disclosure and panel transitions with ordered effects |
| `async/hostmodel` | Finite host with independently numbered requests |
| `spec` | Scenario parser, typed clauses, bounded breadth-first explorer and shortest traces |
| `source` | Source-bound JavaScript execution, primitive contracts, storage model and proof receipts |
| `internal/gate` | Refuse an unverified Go build; prove and compile the same snapshot |
| `examples` | Standalone Details dialog and asynchronous session demonstration |
| `conformance` | Optional, separate browser-host conformance lane |

## What a pass does and does not mean

| Evidence | Covers | Does not cover |
|---|---|---|
| Scalar proof | Inputs admitted by the four contracts | Their callers or arbitrary sequences |
| Bounded scenario exploration | All explored orders within the declared model and bounds | Behaviour outside that model |
| Source proof | Selected actual JavaScript functions and modelled document/storage primitives | Full browser semantics or arbitrary JS |
| Browser conformance lane | A specified synthetic host script on an observed engine | All orders, physical paint, focus, accessibility |

UIProof does not establish physical paint, actual screen-reader announcements,
layout, keyboard behaviour, input routing, network/server integration or all
possible event interleavings. Keep real browser tests where those behaviours
matter. The compiler, checker, explorer, primitive contracts and wording of
the claims are part of the trusted boundary. There is no measured general
speedup claim or promise of full verification parity.

## Native source checker scope

The native Go committed-source checker consumes an exact externally pinned
Git commit and proof pin. Qualified releases certify only the admitted
committed-source obligations under their verified manifest; unqualified
development evidence, refused operations and incomplete coverage never
become a verdict. Its CLI does not yet implement the producer's optional
`--findings` or direct `--tree` invocation. Those remain explicit unsupported
native options rather than a claim of complete command-line parity; the
separate producer reference still supports them. The consumer never
invokes that producer, Node, Playwright or a browser as a fallback.

## Development

With Node.js 26:

```sh
node --test source/source.test.mjs
node --test conformance/bundle.test.mjs
```

Go unit tests that do not require the pinned scalar checker:

```sh
go test ./async/... ./spec ./examples/session/app
```

On the supported platform after `out/uiproof setup`, the complete Go suite is
`go test ./...`. The optional [browser conformance lane](conformance/README.md)
requires Node, the pinned Playwright dependency, installed matching engines,
and a clean checkout to stage the bundle; it is separate from consumer proof.

## Companion project

[GoProof](https://github.com/darrenoakey/goproof) checks Go functions against
contracts in its currently supported subset. UIProof uses an exact pinned
GoProof release for the four scalar rules in the session demonstration.
GoProof's [UIProof overview](https://github.com/darrenoakey/goproof/blob/main/docs/uiproof.md)
describes the complementary approach.

## License

UIProof's published source is under the [MIT License](LICENSE).
See [third-party dependencies](THIRD_PARTY.md) for independently licensed
components.
