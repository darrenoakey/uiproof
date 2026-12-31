// Builds the browser bundle. This is the only part that needs Go. It needs no
// GoProof: that belongs to `uiproof build`.
//
//   node stage.mjs NEW_DIRECTORY
//
// Exit 0: the bundle is sealed and its digest and run command are printed.
// Exit 2: nothing was staged, because the machine is busy or a step failed.
import {execFileSync} from "node:child_process";
import {copyFileSync, cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from "node:fs";
import os from "node:os";
import path from "node:path";
import {seal} from "./bundle.mjs";
import {busy} from "./capacity.mjs";

const here = import.meta.dirname, root = path.resolve(here, "..");
const GO = "go1.27.1"; // the toolchain `uiproof build` pins

const config = JSON.parse(readFileSync(path.join(root, "examples/session/uiproof.json"), "utf8"));
const HOST = "examples/session/browser/main_js.go";
// A fault must fail at exactly this step. The key-only fault is the model's own.
const faults = [
  {name: "noop-renderer", file: HOST, old: "\t\t\tr.render(effect.View)\n", new: "", step: "open A1"},
  {name: "loaded-not-rendered", file: HOST, old: "\t\tr.add(\"listitem\", v.Content.Value)\n", new: "", step: "deliver A2"},
  {...config.mutants.find((m) => m.name === "resource-key-only"), step: "deliver A1 late"},
];

const env = {...process.env, GOOS: "js", GOARCH: "wasm", GOENV: "off", GOFLAGS: "", GOWORK: "off", GOPROXY: "off", GOTOOLCHAIN: GO, CGO_ENABLED: "0"};
const go = (...args) => execFileSync("go", args, {cwd: root, encoding: "utf8", env}).trim();
const git = (...args) => execFileSync("git", args, {cwd: root, encoding: "utf8"}).trim();

// build compiles the host. A fault is laid over the source; no file is changed.
// Without -buildvcs=false the bytes would depend on the state of the checkout.
function build(out, work, fault) {
  const args = ["build", "-trimpath", "-buildvcs=false", "-o", out];
  if (fault) {
    const file = path.join(root, fault.file);
    const text = readFileSync(file, "utf8");
    if (text.split(fault.old).length !== 2) throw new Error(`fault ${fault.name}: its text is not in ${fault.file} exactly once`);
    const changed = path.join(work, `${fault.name}.go`);
    const overlay = path.join(work, `${fault.name}.json`);
    writeFileSync(changed, text.replace(fault.old, () => fault.new));
    writeFileSync(overlay, JSON.stringify({Replace: {[file]: changed}}));
    args.push("-overlay", overlay);
  }
  go(...args, "./examples/session/browser");
}

function stage(target) {
  const reason = busy();
  if (reason) throw new Error(reason);
  const changes = git("status", "--porcelain");
  if (changes) throw new Error(`the checkout differs from its commit:\n${changes}`);
  mkdirSync(target); // fails if it exists
  const work = mkdtempSync(path.join(os.tmpdir(), "uiproof-stage-"));
  try {
    build(path.join(target, "fixed.wasm"), work);
    for (const fault of faults) build(path.join(target, `${fault.name}.wasm`), work, fault);
    copyFileSync(path.join(go("env", "GOROOT"), "lib/wasm/wasm_exec.js"), path.join(target, "wasm_exec.js"));
    for (const name of ["run.mjs", "script.mjs", "bundle.mjs", "capacity.mjs", "engines.mjs", "package.json"]) copyFileSync(path.join(here, name), path.join(target, name));
    copyFileSync(path.join(root, "source/contract.mjs"), path.join(target, "contract.mjs"));
    cpSync(path.join(here, "node_modules/playwright-core"), path.join(target, "node_modules/playwright-core"), {recursive: true});
    return seal(target, {commit: git("rev-parse", "HEAD"), go: GO, faults: faults.map(({name, step}) => ({name, step}))});
  } catch (error) {
    rmSync(target, {recursive: true, force: true});
    throw error;
  } finally {
    rmSync(work, {recursive: true, force: true});
  }
}

const target = process.argv[2] && path.resolve(process.argv[2]);
try {
  if (!target || process.argv.length !== 3) throw new Error("usage: node stage.mjs NEW_DIRECTORY");
  const digest = stage(target);
  console.log(`bundle ${digest}\nnode ${path.join(target, "run.mjs")} --digest ${digest} --out NEW_FILE.json`);
} catch (error) {
  console.error(`nothing staged: ${error.message}`);
  process.exitCode = 2;
}
