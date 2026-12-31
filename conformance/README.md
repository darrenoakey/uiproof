# Browser conformance lane

The build proves the transitions. This lane asks a smaller question of real
engines: does a browser host that performs those transitions' effects keep them
true in a DOM? It is synthetic, separate from the proof, and never part of
`uiproof build`.

```sh
cd conformance && npm ci --ignore-scripts      # once, where the bundle is staged
node stage.mjs /path/to/new-bundle             # needs Go; prints the digest and the next command
node /path/to/new-bundle/run.mjs --digest SHA256 --out /path/to/new-result.json
node --test bundle.test.mjs                    # the bundle checks; no engine, no Go
```

## Two halves

| | `stage.mjs` | `run.mjs` |
|---|---|---|
| Needs | Go 1.27.1 and a clean checkout | Node, and engines already installed |
| Does not need | GoProof, a browser | Go, GoProof, a checkout, installs, a network |
| Writes | A new sealed bundle | One new result file, never replaced |

The bundle holds the compiled hosts, the script, and the pinned
`playwright-core`. Its digest covers every file, and the runner refuses a bundle
with anything missing, added or changed. The bundle holds the compiled standalone demonstration hosts. It is generated locally and is not part of the source distribution.

Both halves refuse to start on a busy machine: a one-minute load above twice the
processor count, or another automated browser running.

The host is `examples/session/browser`: Go compiled to WebAssembly, using the
same `async` package as the proof. It never cancels a request, so late replies
reach the component.

## Held replies

The server holds every response open. Each line it writes is one delivery, so it
can answer late, answer out of order and answer twice, without timers. Both
openings ask for the same URL; the server knows them only by order of arrival.
Payloads are `children A1` and `children A2`.

| Step | Expected DOM |
|---|---|
| open A1 | expanded, busy, already so when the request left |
| close | collapsed, not visible |
| reopen as A2 | expanded, busy |
| deliver A1 late | still busy, no DOM mutation |
| deliver A2 | shows `children A2`, not busy |
| repeat A1 | unchanged, no DOM mutation |
| repeat A2 | unchanged, no DOM mutation |

A step that must do nothing waits until the host says it has handled the reply,
then two animation frames, and only then reads the DOM. So "nothing happened" is
not "nothing happened yet".

Three faulty hosts must fail, each at a named step: one that never renders
(`open A1`), one that drops the loaded content (`deliver A2`), and one that
matches replies by row only (`deliver A1 late`).

## Primitive contract

`source/contract.mjs` states what the source proofs assume of a document. This
lane runs the same cases in each engine. It belongs to UIProof alone: an
application that is proved with UIProof starts no browser.
This public export includes the standalone host and generic primitive contract. Application-specific recorded tapes and private contract integrations are not included.

## What a pass shows

| Layer | Evidence | Not shown |
|---|---|---|
| State and DOM | Attributes, visible text and mutations after each step | Other scripts and orders; the model covers those |
| Chance to paint | Two animation frames ran after each step | That a frame was presented |
| Engine drawing | Headless screenshots of the three states differ | What a screen showed, or when |
| Physical paint | Nothing | Everything |
| Announcements | `role` and text are in the DOM | Whether any screen reader spoke |

## Verdicts

Each engine has its own result:

- `conforms`: the script held and every fault was refused at its named step.
- `does not conform`: it did not.
- `absent`: the exact revision Playwright pins is not installed. No other
  revision and no system browser is used in its place.
- `not observed`: it would not start, timed out, or the machine became busy.

Exit 0 means every engine asked for conforms. Exit 1 means one does not. Exit 2
means one was absent or not observed, or nothing was run.

Pinned engines for `playwright-core` 1.65.1: Chromium headless shell 1255,
Firefox 1572, WebKit 2388.
