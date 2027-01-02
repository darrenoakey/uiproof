// Runs a sealed bundle in the engines already installed here, one at a time. It
// needs Node and nothing else: no Go, GoProof, checkout, install or network.
//
//   node run.mjs --digest SHA256 --out NEW_FILE.json [--engines chromium,firefox,webkit]
//
// The result file is created before the first engine starts and never replaced,
// so one name can hold one run only.
//
// Exit 0: every engine asked for conformed and refused every fault.
// Exit 1: an engine did not conform, or missed a fault.
// Exit 2: an engine was absent or not observed, or nothing was run.
import {readFileSync, realpathSync, writeFileSync} from "node:fs";
import os from "node:os";
import path from "node:path";
import {parseArgs} from "node:util";
import {open} from "./bundle.mjs";
import {busy} from "./capacity.mjs";
import {ENGINES as ALL, installed} from "./engines.mjs";

const here = import.meta.dirname;

async function observe(playwright, name, manifest) {
  const {file, present} = installed(playwright, name);
  if (!present) return {status: "absent", because: `the pinned ${name} is not at ${file}; nothing was used in its place`};
  const reason = busy();
  if (reason) return {status: "not observed", because: reason};
  const {attempt, primitives} = await import("./script.mjs");
  const {cases, expected} = await import("./contract.mjs");
  const read = (file) => readFileSync(path.join(here, file));
  const wasmExec = read("wasm_exec.js");
  let browser, phase = "launch";
  try {
    browser = await playwright[name].launch({headless: true, timeout: 60000});
    phase = "primitives";
    const primitiveObservations = {};
    const broken = await primitives(browser, cases, expected, (key, value) => {
      if (Object.hasOwn(primitiveObservations, key)) throw new Error("duplicate primitive observation");
      primitiveObservations[key] = value;
    });
    if (!Object.hasOwn(primitiveObservations, "strictOptionSelectedness") || !Object.hasOwn(primitiveObservations, "enterActivation")) throw new Error("missing engine-specific primitive observation");
    phase = "fixed";
    const result = {version: browser.version(), primitives: {checked: Object.keys(cases).length, broken, observations: primitiveObservations}, fixed: await attempt(browser, read("fixed.wasm"), wasmExec), faults: {}};
    let good = result.fixed.conforms && broken.length === 0;
    for (const fault of manifest.faults) {
      phase = `fault ${fault.name}`;
      const seen = await attempt(browser, read(`${fault.name}.wasm`), wasmExec);
      const refused = !seen.conforms && seen.failed === fault.step;
      result.faults[fault.name] = {refused, expected: fault.step, failed: seen.failed, because: seen.because};
      good &&= refused;
    }
    return {status: good ? "conforms" : "does not conform", ...result};
  } catch (error) {
    return {status: "not observed", because: `${phase}: ${String(error.message).split("\n")[0]}`};
  } finally {
    await browser?.close();
  }
}

async function main() {
  const {values: {digest, out, engines: list}} = parseArgs({options: {
    digest: {type: "string"}, out: {type: "string"}, engines: {type: "string", default: ALL.join(",")},
  }});
  const engines = list.split(",");
  if (!digest || !out || engines.some((name) => !ALL.includes(name))) throw new Error("usage: node run.mjs --digest SHA256 --out NEW_FILE.json [--engines chromium,firefox,webkit]");
  if (`${realpathSync(path.dirname(path.resolve(out)))}${path.sep}`.startsWith(realpathSync(here) + path.sep)) throw new Error("the result must not be written into the bundle");
  const manifest = open(here, digest);
  const reason = busy();
  if (reason) throw new Error(reason);

  const report = {
    schema: "uiproof.conformance/2",
    status: "incomplete",
    bundle_sha256: digest, commit: manifest.commit, host_sha256: manifest.files["fixed.wasm"],
    machine: `${os.platform()} ${os.arch()}, ${os.cpus().length} processors, load ${os.loadavg()[0].toFixed(1)}`,
    engines: {},
    evidence: {
      dom: "read from the page after each step",
      frames: "two animation frames ran after each step; that is a chance to paint, not proof of it",
      pictures: "headless screenshots differ between states; they are the engine's own drawing on request",
      physical_paint: "not observed",
      announcements: "not observed: role and text are in the DOM, but no screen reader or accessibility API was used",
    },
  };
  const save = (flag) => writeFileSync(out, `${JSON.stringify(report, null, 2)}\n`, {flag});
  save("wx");
  const playwright = await import("playwright-core"); // only after its files were checked
  for (const name of ALL) {
    const seen = engines.includes(name) ? await observe(playwright, name, manifest) : {status: "not asked for"};
    report.engines[name] = seen;
    save("w");
    console.log(`${name} ${seen.version ?? ""}: ${seen.status}${seen.because ? `, ${seen.because}` : ""}`);
    for (const {name, got} of seen.primitives?.broken ?? []) console.log(`  primitive "${name}" gave ${got}`);
    if (seen.primitives?.observations) console.log(`  primitive engine observations ${JSON.stringify(seen.primitives.observations)}`);
    if (seen.fixed && !seen.fixed.conforms) console.log(`  failed at "${seen.fixed.failed}": ${seen.fixed.because}`);
    for (const [fault, {refused, failed}] of Object.entries(seen.faults ?? {})) console.log(`  fault ${fault}: ${refused ? `refused at "${failed}"` : "MISSED"}`);
  }
  const asked = engines.map((name) => report.engines[name].status);
  report.status = "complete";
  save("w");
  return asked.includes("does not conform") ? 1 : asked.every((status) => status === "conforms") ? 0 : 2;
}

try {
  process.exitCode = await main();
} catch (error) {
  console.error(`nothing run: ${error.message}`);
  process.exitCode = 2;
}
