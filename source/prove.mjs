// Proves a specification against shipped JavaScript. It needs Node and git, and
// starts no browser.
//
//   node prove.mjs SPEC.mjs --repo DIR --commit SHA --out NEW_FILE.json [--strict] [--mutants] [--findings]
//   node prove.mjs SPEC.mjs --tree DIR ...      the files as they lie in DIR, for a build that has them checked out
//   ... --brief                                 the first violation is told, without the search for a shortest one
//   ... --input FILE                            what the application itself answered, for a specification that asks
//
// Beside a VENDORED.json (see vendor.mjs), it refuses files that differ from it.
//
// Exit 0: every case holds within its bounds, and every fault asked about was
// refused. Exit 1: a violation, or a fault that was missed. Exit 2: no verdict.
import {existsSync, readFileSync, writeFileSync} from "node:fs";
import {Session} from "node:inspector/promises";
import path from "node:path";
import {parseArgs} from "node:util";
import {pathToFileURL} from "node:url";
import {Program, Refusal, fromGit, fromTree, objectId, sha256} from "./bind.mjs";
import {explore} from "./explore.mjs";
import {VERSION} from "./primitives.mjs";
import {closure, vendored} from "./vendor.mjs";

// Per search. Processor time, so that a busy machine alone gives no refusal, and
// a ceiling on the clock.
const LIMITS = {maxPaths: 200000, processorSeconds: 120, seconds: 1200};

const cpuSince = (start) => { const used = process.cpuUsage(start); return Math.round((used.user + used.system) / 1000); };

async function proveCase(spec, {source, modules}, setup, edit, any = false) {
  const program = new Program(source, edit, modules), reached = {}, began = performance.now(), cpu = process.cpuUsage();
  const count = (what) => { reached[what] = (reached[what] ?? 0) + 1; };
  const result = await explore(program, () => spec.world(program, setup, count), {maxPaths: LIMITS.maxPaths, any, late: () => cpuSince(cpu) > LIMITS.processorSeconds * 1000 || performance.now() - began > LIMITS.seconds * 1000});
  const missing = setup.reach.filter((what) => !reached[what]);
  if (!result.violation && missing.length) throw new Refusal(`case ${setup.name} never gets to: ${missing.join("; ")}`);
  return {program, result: {case: setup.name, status: result.violation ? "violated" : "holds", ...result, reached, milliseconds: Math.round(performance.now() - began), cpu_milliseconds: cpuSince(cpu)}};
}

// unexecuted lists the parts of the subject that no path ran, by source line. A
// subject is a function, a handler by its first line, or a method of a module's
// class, as Module.method.
const named = (subject) => /^\w+\.\w+$/.test(subject) ? subject.split(".") : [subject];
function unexecuted(coverage, programs, subject) {
  const seen = new Map(); // name -> offsets that ran in some case
  const units = new Set(subject.map((name) => named(name)[0]));
  for (const {url, functions} of coverage) {
    // An excerpt's bound name is its exact source, including newlines.
    const name = /^bound:(.+)$/s.exec(url)?.[1];
    if (!units.has(name)) continue;
    const bound = programs.map((program) => program.compiled.get(name)).find(Boolean);
    const ran = new Uint8Array(bound.prefix + bound.code.length);
    for (const {ranges} of functions) for (const {startOffset, endOffset, count} of ranges) ran.fill(count ? 1 : 0, startOffset, endOffset);
    const all = seen.get(name) ?? {bound, ran: new Uint8Array(ran.length)};
    ran.forEach((hit, i) => { all.ran[i] |= hit; });
    seen.set(name, all);
  }
  return subject.flatMap((name) => {
    const [unit, method] = named(name), all = seen.get(unit);
    if (!all) return [`${name}: never ran`];
    const lines = all.bound.code.split("\n");
    const first = method ? lines.findIndex((line) => new RegExp(`^    (?:async )?${method}\\(.*\\{`).test(line)) : 0;
    const last = !method ? lines.length - 1 : /\}$/.test(lines[first] ?? "") ? first : lines.findIndex((line, i) => i > first && line === "    }");
    if (first < 0 || last < 0) throw new Refusal(`${name} is not in the source`);
    let at = all.bound.prefix;
    return lines.flatMap((line, i) => {
      if (i < first || i > last) { at += line.length + 1; return []; }
      const missed = [...line].filter((_, column) => !all.ran[at + column]).join("").trim();
      at += line.length + 1;
      return /\w/.test(missed) ? [`${unit === name ? "" : `${unit} `}${all.bound.line + i}: ${missed}`] : [];
    });
  });
}

async function main() {
  const {values: options, positionals} = parseArgs({allowPositionals: true, options: {
    repo: {type: "string"}, commit: {type: "string"}, out: {type: "string"}, mutants: {type: "boolean"}, findings: {type: "boolean"}, strict: {type: "boolean"}, tree: {type: "string"}, input: {type: "string"}, brief: {type: "boolean"},
  }});
  const named = options.tree ? !options.repo && !options.commit : options.repo && options.commit;
  if (positionals.length !== 1 || !named || !options.out) throw new Refusal("usage: node prove.mjs SPEC.mjs (--repo DIR --commit SHA | --tree DIR) --out NEW_FILE.json [--input FILE] [--strict] [--mutants] [--findings]");
  const began = performance.now(), here = import.meta.dirname, specFile = path.resolve(positionals[0]);
  const vendor = existsSync(path.join(here, "VENDORED.json")) ? vendored(here) : undefined;
  const spec = await import(pathToFileURL(specFile));
  const read = (file) => options.tree ? fromTree(options.tree, file) : fromGit(options.repo, options.commit, file);
  const id = (file) => options.tree ? read(file).blob : objectId(options.repo, options.commit, file);
  const source = read(spec.file), input = options.input && readFileSync(options.input);
  const modules = Object.fromEntries(Object.entries(spec.modules ?? {}).map(([name, file]) => [name, read(file)]));
  const shipped = {source, modules}, identity = ({file, blob, text}) => ({file, blob, sha256: sha256(text)});
  const digest = (file) => sha256(readFileSync(file));
  // Every edit has to fit the source before any time is spent.
  for (const edit of [...options.mutants ? spec.mutants : [], ...options.findings ? spec.findings.map((finding) => finding.candidate) : []]) new Program(source, edit, modules);
  // Strictly, the shipped source may not keep what the findings name.
  const cases = options.strict ? spec.cases.map((setup) => ({...setup, strict: true})) : spec.cases;
  const receipt = {
    schema: "uiproof.source-proof/1", status: "no verdict", strict: Boolean(options.strict),
    source: {commit: source.commit, ...identity(source), modules: Object.values(modules).map(identity)},
    proof: {spec: path.relative(here, specFile), spec_sha256: digest(specFile), ...vendor && {vendored_from: vendor}, spec_files_sha256: Object.fromEntries(closure(specFile).map((file) => [path.relative(here, file), digest(file)])), primitives: VERSION, node: process.version,
      engine_sha256: Object.fromEntries(["bind.mjs", "explore.mjs", "primitives.mjs", "prove.mjs"].map((file) => [file, digest(path.join(here, file))]))},
    boundaries: spec.boundaries, cases: [],
  };
  const save = (flag) => writeFileSync(options.out, `${JSON.stringify(receipt, null, 2)}\n`, {flag});
  save("wx"); // a receipt is never replaced
  try {
    // What the proof reads besides the source, checked against the same commit.
    if (input) receipt.input_sha256 = sha256(input);
    if (spec.prepare) receipt.inputs = spec.prepare({read, id, input: input?.toString("utf8")});
    const session = new Session();
    session.connect();
    await session.post("Profiler.enable");
    await session.post("Profiler.startPreciseCoverage", {callCount: true, detailed: true});
    const programs = [];
    for (const setup of cases) {
      const {program, result} = await proveCase(spec, shipped, setup, undefined, options.brief);
      programs.push(program);
      receipt.cases.push(result);
      console.log(`${result.status}  ${result.case}: ${result.states} states, ${result.paths} complete orders, up to ${result.longest} events, ${result.milliseconds} ms (${result.cpu_milliseconds} ms of processor)`);
      if (result.violation) console.log(`  ${result.violation.because}\n  after: ${result.violation.trace.join(", ")}`);
    }
    receipt.unexecuted = unexecuted((await session.post("Profiler.takePreciseCoverage")).result, programs, spec.subject);
    session.disconnect();
    receipt.bound = Object.fromEntries(programs.flatMap((program) => [...program.compiled]).map(([name, {kind, line, digest}]) => [name, {kind, line, sha256: digest}]));
    receipt.proof_milliseconds = Math.round(performance.now() - began);
    receipt.proof_cpu_milliseconds = cpuSince(); // since the process started
    let good = receipt.cases.every((result) => result.status === "holds");

    if (options.mutants) {
      receipt.mutants = [];
      for (const mutant of spec.mutants) {
        let by = null; // the first case that refuses it is enough
        // A fault may name the cases it is for, and what must be wrong then.
        for (const setup of cases.filter((one) => !mutant.cases || mutant.cases.includes(one.name))) {
          const {result} = await proveCase(spec, shipped, setup, mutant, options.brief);
          if (result.violation && (!mutant.says || result.violation.because.includes(mutant.says))) { by = {case: setup.name, ...result.violation}; break; }
        }
        receipt.mutants.push({name: mutant.name, refused: by !== null, by});
        good &&= by !== null;
        console.log(by ? `refused  ${mutant.name} (${by.case}): ${by.trace.join(", ")}` : `MISSED  ${mutant.name}`);
      }
    }
    if (options.findings) {
      receipt.findings = [];
      for (const finding of spec.findings) for (const name of finding.cases) {
        // `known` lets the shipped source keep an earlier finding, so that this
        // one is judged on its own. The candidate is always judged strictly.
        const setup = {...spec.cases.find((one) => one.name === name), strict: true, ...finding.with};
        const {result: asShipped} = await proveCase(spec, shipped, {...setup, strict: !finding.known});
        const {result: candidate} = await proveCase(spec, shipped, setup, finding.candidate);
        receipt.findings.push({name: finding.name, case: name, shipped: asShipped, candidate: {...finding.candidate, ...candidate}});
        console.log(`finding  ${finding.name} (${name}): shipped ${asShipped.status}${asShipped.violation ? ` after ${asShipped.violation.trace.join(", ")}` : ""}; candidate ${candidate.status}`);
      }
    }
    receipt.status = good ? "holds" : "violated";
    return good ? 0 : 1;
  } catch (error) {
    receipt.problem = error.message;
    throw error;
  } finally {
    receipt.total_milliseconds = Math.round(performance.now() - began);
    save("w");
    console.log(`${receipt.status}: ${source.file} at ${source.commit.slice(0, 12)}, ${receipt.total_milliseconds} ms`);
  }
}

try {
  process.exitCode = await main();
} catch (error) {
  console.error(`no verdict: ${error instanceof Refusal ? error.message : error.stack}`);
  process.exitCode = 2;
}
