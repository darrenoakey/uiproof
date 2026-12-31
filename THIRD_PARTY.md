# Third-party dependencies

UIProof's own exported source is MIT-licensed; see LICENSE.
Third-party components remain under their own licenses. This repository
does not vendor their source or binaries.

| Component | Use | License |
|---|---|---|
| [GoProof](https://github.com/darrenoakey/goproof), pinned v0.2.0-alpha.1 | Optional scalar checker installed by the Go build-gate setup command, with a verified digest | Apache License 2.0, as stated in that release |
| [Playwright Core](https://github.com/microsoft/playwright), pinned 1.65.1 | Optional standalone browser-host conformance lane; declared in the npm lockfile | Apache License 2.0 |
| Go toolchain and standard library | Compile and run Go source; stage WebAssembly host using the installed toolchain | Distributed under Go's own BSD-style license |
| Node.js and optional browser engines | Run source checker and optional browser-host conformance | Their respective distribution licenses |

The optional setup/install commands fetch dependencies separately. The
source-only checkout contains no dependency installation directory, generated
browser bundle, application data, captured private scenarios, credentials or
execution receipts.
