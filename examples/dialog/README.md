# Standalone UIProof example: a Details dialog

This small standalone browser component does not depend on a private application or a Go runtime. Open index.html to try the nonmodal dialog manually. The same actual app.js is the subject of UIProof's source-bound proof; the qualified native committed-source checker needs no Node or browser. Follow the [native quickstart](../../README.md#quickstart-prove-a-real-details-dialog-with-the-native-checker) using the [exact public qualification fixture](native-fixture/README.md).

Given two named items, each has its own Details button.
When either button is pressed, its dialog shows that item's name and size.
When Close is pressed, the dialog is hidden.
When another item is pressed while the dialog is open, the visible content is replaced.

For the separate producer/dev reference, from the UIProof module directory with Node 26:

```sh
node source/prove.mjs source/examples/dialog.mjs --tree . --out dialog-proof.json --mutants
```

Use a previously absent receipt path. Exit 0 means the bounded source claims held and all seven deliberate faults were refused. Here the checker explores all four-press orders over the two item buttons and close while open; it reads the production functions from app.js, rather than a second implementation of the dialog. The check does not prove HTML bootstrap, physical paint, layout, focus, real pointer input or browser accessibility. Those require producer conformance or browser checks as appropriate.

For a committed application, substitute `--repo DIR --commit FULL_COMMIT` for `--tree .`; the proof receipt then names the exact committed application source.
