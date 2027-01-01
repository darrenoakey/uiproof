# Third-party dependencies

UIProof's own exported source is MIT-licensed; see LICENSE.
Third-party components remain under their own licenses. This repository
does not vendor their source or binaries, except the documented adapted
coverage reporting algorithm and its retained license.

| Component | Use | License |
|---|---|---|
| [GoProof](https://github.com/darrenoakey/goproof), pinned v0.2.0-alpha.1 | Optional scalar checker installed by the Go build-gate setup command, with a verified digest | Apache License 2.0, as stated in that release |
| [Playwright Core](https://github.com/microsoft/playwright), pinned 1.65.1 | Optional standalone browser-host conformance lane; declared in the npm lockfile | Apache License 2.0 |
| Go toolchain and standard library | Compile and run Go source; stage WebAssembly host using the installed toolchain | Distributed under Go's own BSD-style license |
| Node.js and optional browser engines | Separate producer-only source-reference and browser-host conformance; not consumer runtime | Their respective distribution licenses |
| [go-quickjs](https://github.com/go-quickjs/go-quickjs), upstream d0a94013f9ff8082344d5af696bdda342f1bf1ed | Pure-Go ECMAScript engine for native development checker; independently reviewed derived engine fork | MIT, The go-quickjs Authors; original license and notices retained in fork |
| [V8 source coverage algorithm](https://github.com/nodejs/node/blob/v24.24.0/deps/v8/src/debug/debug-coverage.cc), V8 13.6.233.17-node.66 | Adapted block-range reporting transformation for native observed counters only; no V8 runtime in consumer | BSD-style; original [V8 LICENSE](third_party/licenses/V8-LICENSE) retained |

The optional setup/install commands fetch dependencies separately. The
source-only checkout contains no dependency installation directory, generated
browser bundle, application data, captured private scenarios, credentials or
execution receipts.
