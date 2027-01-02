# UIProof

**Check user-interface behaviour across event orders, not just one scripted path.**

UIProof is an experimental, bounded UI proof and build-gate toolkit. Describe
what a user should observe, then check the reachable orders of presses, replies,
failures and other events under explicit modelling bounds. A violation includes
a trace. A limit, unsupported operation or unbound assertion is not a pass.

Two complementary paths are included:

- **Native source proof:** execute an application's own JavaScript
  functions under a small checked document contract in the pure-Go verifier.
  Consumers need no Git, Node, browser or application server.
- **Go transition proof and build gate:** verify scalar transition rules with
  a pinned GoProof checker, explore Given/When/Then scenarios over shared
  transition code, and compile the example only if the checks succeed.

## Quickstart: prove a real Details dialog with the native checker

The standalone `uiproof prove` command reads ordinary files from an input
directory. It needs no Git checkout, CI system, commit, pin, Node, browser,
Playwright or server. Normal proof runs execute the declared scenarios,
not deliberately faulty versions. Negative controls and physical browser
conformance belong to UIProof's own testing.

The source-branch example below builds the new command with Go 1.27. The
previous published native artifacts implement the historical command, not
this new CLI; a standalone binary has not yet been released.

From the UIProof source directory:

```sh
work="$(mktemp -d)"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$work/uiproof" ./cmd/uiproof
mkdir -p "$work/input/examples/dialog" "$work/input/source/examples"
cp examples/dialog/app.js "$work/input/examples/dialog/"
cp source/examples/dialog.mjs "$work/input/source/examples/"
cp source/bind.mjs source/explore.mjs source/primitives.mjs "$work/input/source/"
"$work/uiproof" prove --root "$work/input" \
  --spec source/examples/dialog.mjs --kit source --timeout 30s \
  --out "$work/dialog-proof.json"
```

The ordinary input directory contains only application/specification/runtime
files; it is not a repository. The two Details buttons must show their own
name and size, selecting another item must replace visible content, and
Close must hide the dialog. The receipt reports actual bounded explorations,
source content digests and coverage. Exit 0 means the positive proof holds;
exit 1 is an actual violation with a witness; exit 2 is no verdict. Unsupported
operations and incomplete coverage are not passing proofs.

Use the same command with your own ordinary input directory and proof
specification. The checker does not know or care how you obtained those
files. If a separate application or release gate needs provenance or
artifact qualification, that is its responsibility outside UIProof.

The engine verifies bounded source behaviour, not physical browser layout,
native input, accessibility or application-server behaviour. Keep actual
browser and end-to-end tests where those boundaries matter.

## Historical qualified native.2 fixture (legacy command)

**No Go build, Node, browser, Playwright or server is needed to run this
example.** You need Git, curl and a SHA-256 utility on a supported macOS or
Linux architecture. Download the qualified
[v0.1.0-native.2 prerelease](https://github.com/darrenoakey/uiproof/releases/tag/v0.1.0-native.2)
binary, check its exact reviewed digest, then prove the committed example.

The demo has two buttons: **Details: Blue kite** and **Details: Green
bench**. Each must show its own name and size, Close must hide the dialog,
and selecting another item while open must replace the visible content.
The specification explores the bounded orders of up to four presses.

Copy this block into a shell from a directory where `uiproof-quickstart` does
not exist. The SHA-256 values and fixture commit are fixed independently
reviewed identities; do not derive the expected pin digest from an
unreviewed application candidate.

```sh
(
  set -eu
  git clone https://github.com/darrenoakey/uiproof.git uiproof-quickstart
  cd uiproof-quickstart

  verify_sha256() {
    if command -v sha256sum >/dev/null 2>&1; then
      printf '%s  %s\n' "$1" "$2" | sha256sum -c -
    else
      printf '%s  %s\n' "$1" "$2" | shasum -a 256 -c -
    fi
  }

  case "$(uname -s)/$(uname -m)" in
    Darwin/arm64)
      platform=darwin-arm64
      binary_sha=60ad5b492d792e6b65f5b8d9f4802701b0892ca796420637e40b9bacb0d4f9a5 ;;
    Darwin/x86_64)
      platform=darwin-amd64
      binary_sha=c50bdf9940464b671dfa5e2aee8d9b384d4987d9820098dbd04673ac7ebed9f6 ;;
    Linux/x86_64)
      platform=linux-amd64
      binary_sha=56c2732f72bfbaf348b9c3124a885fd28067daffa98858cad40b3699836752c2 ;;
    Linux/aarch64|Linux/arm64)
      platform=linux-arm64
      binary_sha=a826369005686ed2a19f82560026f88f69976fb8191ba5abbd810c4d6e032984 ;;
    *) echo "No pinned native artifact for this platform" >&2; exit 2 ;;
  esac
  release=https://github.com/darrenoakey/uiproof/releases/download/v0.1.0-native.2
  curl --fail --location --proto '=https' --proto-redir '=https' "$release/native-artifact-manifest.json" -o native-artifact-manifest.json
  verify_sha256 08a4674fd39a56e89814dab3b3953d16eae62731eb450c4f1a98065fefbbb29f native-artifact-manifest.json
  curl --fail --location --proto '=https' --proto-redir '=https' "$release/uiproof-source-$platform" -o uiproof-source
  verify_sha256 "$binary_sha" uiproof-source
  chmod +x uiproof-source

  bundle=examples/dialog/native-fixture/fixture.bundle
  verify_sha256 c58a4bc3112b08d112e2abd0830e1cb842d7ced228ac7031922826583df017fa "$bundle"
  git clone --branch arch-positive "$bundle" native-dialog
  positive=32f612dbfdf659d9a8e44b8cccedf9a2f99f90e6
  pin_sha=80b809a6666f5630246120f0e2489e3d30fabe8e837a30bf3edeea64c7c1b755
  git -C native-dialog checkout --detach "$positive"
  test "$(git -C native-dialog rev-parse HEAD)" = "$positive"
  verify_sha256 "$pin_sha" native-dialog/pin.json

  ./uiproof-source --repo "$PWD/native-dialog" --commit "$positive" \
    --pin pin.json --pin-sha256 "$pin_sha" --proof dialog \
    --out "$PWD/dialog-proof.json" --mutants
)
```

**Expected result (exit 0):**

```text
holds: 1 scenarios, 7 named faults refused
```

One scenario is not seven scenarios: the seven named negative controls are
separate faults that must be rejected. In the actual qualified dialog receipt,
both the wrong-title and wrong-size mutations were refused after
`press Details: Green bench` — the wrong item can look like a perfectly open
dialog, but it must still fail. Read the receipt in `dialog-proof.json` and
compare with the [original native qualification receipt](examples/dialog/native-fixture/evidence/dialog.native.json).
The bundle preserves the exact already-qualified commit. Its
[plain source snapshot and manifest](examples/dialog/native-fixture/README.md)
are available for review, not generated on the fly.

### See a violated proof and a wrong qualification pin

From the `uiproof-quickstart` directory created above, use a new output filename
for each run. The same public fixture bundle includes two independent negative
commits. The first changes an actual source function in the separate union
example (not a fabricated failed Details fixture). It is the exact prior
native violation:

```sh
./uiproof-source --repo "$PWD/native-dialog" \
  --commit 1434b390d02076926ed691490f1ec812f67ba3dd \
  --pin pin.json --pin-sha256 80b809a6666f5630246120f0e2489e3d30fabe8e837a30bf3edeea64c7c1b755 \
  --proof union --out "$PWD/union-violated.json" --mutants
```

It exits **1** (violation). The second commit keeps the Details source but pins
a superseded qualification. Even when the pin file's SHA-256 is supplied
correctly, the native verifier fails closed:

```sh
./uiproof-source --repo "$PWD/native-dialog" \
  --commit 3425cefe96dc6fc837cdfd12988e1f5ca3ee4d8b \
  --pin pin.json --pin-sha256 96d3cf3112063447d1b78357a18c96f89b8d992176ed323155821347a5a60842 \
  --proof dialog --out "$PWD/wrong-manifest.json" --mutants
```

It exits **2** (no verdict), not a passing proof. The original
[violation receipt](examples/dialog/native-fixture/evidence/union-negative.native.json)
and [wrong-qualification receipt](examples/dialog/native-fixture/evidence/wrong-manifest.native.json)
are evidence from the prior public qualification, not newly manufactured
results. A mismatching `--pin-sha256` is also rejected by the committed-input
checker before executing the proof.

The exact public example qualification was run on Linux amd64 and macOS
arm64; all four released binaries have checked build identities. This is
bounded source evidence, not physical browser, layout or application-server
verification. These are historical committed-source qualification records, not requirements of the standalone command. Run real browser tests where layout, native
input, accessibility or end-to-end integration matters.

## Historical committed-source artifact records

The native verifier executes actual reviewed source proof modules and the
application's committed JavaScript in an in-process pure-Go ECMAScript
engine. A reviewed binary needs no Go compiler; source builds use Go 1.27.
The qualified release embeds the reviewed semantic qualification manifest,
and only the exact matching externally verified proof pin can yield a
qualified verdict. Developer builds and developer partition modes remain
explicitly no verdict.

The former committed-source consumer used the following legacy invocation:

```sh
./uiproof-source --repo /path/to/application --commit <full-commit> \
  --pin tools/ci/uiproof.pin.json --pin-sha256 <verified-pin-sha256> \
  --proof <enrolled-proof-name> --out new-receipt.json --mutants
```

A source build of the exact qualified release uses pinned dependencies and the
reviewed build mode (Go 1.27, CGO disabled, trimpath, build VCS metadata
disabled); see the [release qualification manifest](https://github.com/darrenoakey/uiproof/releases/download/v0.1.0-native.2/native-qualification-manifest.json).
Applications must independently verify their actual executable and
qualification identity before admitting a signed gate result. The engine
dependency is pinned without a local replacement:
[UIProof QuickJS v0.1.0-uiproof.1](https://github.com/darrenoakey/uiproof-quickjs/tree/v0.1.0-uiproof.1).
The newer qualified
[v0.1.0-native.3.1 edition](https://github.com/darrenoakey/uiproof/releases/tag/v0.1.0-native.3.1)
uses the published [engine v0.1.0-uiproof.2](https://github.com/darrenoakey/uiproof-quickjs/tree/v0.1.0-uiproof.2)
for exact directive-span coverage and multiline excerpt producer coverage.
The .3.1 edition corrects the .3 artifact manifest metadata; its tested
source, qualification and binaries are unchanged. The newer qualified
[v0.1.0-native.4 edition](https://github.com/darrenoakey/uiproof/releases/tag/v0.1.0-native.4)
adds bounded option disabledness and field placeholder reflection in
primitive contract /20, with separately verified native qualification.

These historical artifacts remain unchanged; their proof pins do not apply to the new ordinary-directory command.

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

The standalone Go checker executes actual JavaScript source and the declared
bounded positive scenarios through the checked primitive runtime. It reports
actual file and module content hashes, not repository or release identities.
It refuses unsupported operations, unbound assertions and incomplete
execution. Historical committed-source and producer-only commands have
different input and evidence formats; they are not required for normal
standalone usage. No fallback invokes Node, Playwright or a browser.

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

The producer's ordinary native engine tests run in standard hosted CI.
The physically isolated runtime test and differential oracles require their
own actual confinement and producer evidence; ordinary-host results alone
cannot qualify those boundaries. The optional [browser conformance lane](conformance/README.md)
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
