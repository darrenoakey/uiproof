# Exact public native qualification fixture

This small generic public demo is the original already-qualified fixture for
[v0.1.0-native.2](https://github.com/darrenoakey/uiproof/releases/tag/v0.1.0-native.2),
not a new test or a private application.

- [fixture.bundle](fixture.bundle) is the 35,172-byte complete Git bundle,
  SHA-256 `c58a4bc3112b08d112e2abd0830e1cb842d7ced228ac7031922826583df017fa`.
  Its three branches are the exact previously exercised synthetic fixtures,
  with no prerequisite objects or external alternates.
- [Reviewable positive source](reviewable/) is the exact plain snapshot of
  the positive commit, including [app.js](reviewable/examples/dialog/app.js),
  [the Details specification](reviewable/source/examples/dialog.mjs),
  [pin.json](reviewable/pin.json), and all vendored closure files. It is
  included to make the binary bundle reviewable.
- [fixture.manifest.json](fixture.manifest.json) lists each positive
  source path's Git blob ID, mode and SHA-256, the three exact commit/pin
  identities, release qualification, and actual original receipt hashes.
- [dialog.native.json](evidence/dialog.native.json) is the actual prior
  qualified Linux amd64 native receipt: one scenario and seven refused
  faults. Both wrong-title and wrong-size were refused on Green bench.
  [dialog.producer.json](evidence/dialog.producer.json) is the exact separate
  producer counterpart.
- [union-negative.native.json](evidence/union-negative.native.json) is the
  actual previously violated **separate union fixture** (one source change),
  and [wrong-manifest.native.json](evidence/wrong-manifest.native.json) is the
  actual Details receipt refusing the superseded qualification. The latter
  uses a correct digest of the intentionally wrong qualification pin, not a
  forged file digest.

The archived raw receipts are generic public fixture evidence, not a recent
test run. They match the hashes in the original qualified release's
[Linux amd64 evidence](https://github.com/darrenoakey/uiproof/releases/download/v0.1.0-native.2/public-qualified-cli-evidence.json).
The [macOS arm64 evidence](https://github.com/darrenoakey/uiproof/releases/download/v0.1.0-native.2/macos-arm64-qualified-evidence.json)
independently records the exact positive commit, pin, one scenario and seven
refused faults. No actual runtime qualification claim is made here for the
other cross-built platforms.

Use the [native consumer quickstart](../../../README.md#quickstart-prove-a-real-details-dialog-with-the-native-checker),
which checks the bundle, pinned binary and committed proof pin before
executing. A clone of the bundle is a real complete Git repository: its
positive branch can be inspected with `git show` and compared to the plain
snapshot. Copying the plain files into a different commit is not the exact
original qualified fixture identity.
