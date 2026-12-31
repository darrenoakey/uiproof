// Splits a proof into parts that each end within minutes, and puts their receipts
// together again.
//
//   node shard.mjs split SPEC.mjs --by OLD_RECEIPT.json --to NEW_DIR [--faults 5]
//   node shard.mjs orders SPEC.mjs --case NAME --of 8 --to NEW_DIR
//   node shard.mjs merge SPEC.mjs --out NEW_FILE.json PART_RECEIPT.json...
//
// Each part is a specification that names some cases, faults and findings of SPEC
// and imports the rest unchanged. The old receipt says which case refused a fault,
// so that the fault runs with that case alone and not with every case before it; it
// is no evidence of anything. Run the parts with prove.mjs --mutants --findings.
// merge refuses unless they are of one source, one tool and this specification, and
// leave no case, fault or finding out. The merged receipt does not say which lines
// no order ran: a part knows only its own.
import {mkdirSync, readFileSync, writeFileSync} from "node:fs";
import path from "node:path";
import {parseArgs} from "node:util";
import {pathToFileURL} from "node:url";
import {Refusal, sha256} from "./bind.mjs";

const name = (one) => one.name;

// share gives a world that follows only some of the orders: those whose first DEPTH
// choices, taken as numbers, fall to share number of. Each order falls to exactly
// one share, and an order with fewer choices to all of them. An order that is cut
// off is counted, so that the rest can be added up.
const DEPTH = 6;
export const share = (world, number, of) => (program, setup, reached) => {
  const whole = world(program, setup, (what) => reached(what)), taken = [];
  let offered = [], choices = 0;
  return {
    ...whole,
    narrow(options) {
      const all = whole.narrow ? whole.narrow(options) : options;
      if (all.length > 1) choices += 1;
      const mine = all.length > 1 && choices === DEPTH ? all.filter((_, i) => [...taken, i].reduce((sum, n) => (sum * 31 + n) % 1000003, 7) % of === number) : all;
      if (all.length && !mine.length) reached(CUT);
      offered = all;
      return mine;
    },
    before(event) { if (offered.length > 1) taken.push(offered.indexOf(event)); return whole.before(event); },
  };
};
const CUT = "(an order left to another share)";
const SHARE = /^(.*) \[share (\d+) of (\d+)\]$/;

// split plans the parts: every case in at least one, every fault and every case of
// a finding in exactly one.
export function split({cases, mutants, findings = []}, old, most) {
  const parts = [];
  for (const setup of cases.map(name)) {
    const faults = mutants.map(name).filter((fault) => old.mutants?.find((one) => one.name === fault)?.by?.case === setup);
    for (let at = 0; at < Math.max(faults.length, 1); at += most) parts.push({cases: [setup], mutants: faults.slice(at, at + most), findings: at ? [] : findings.filter((one) => one.cases.includes(setup)).map(name)});
  }
  const placed = parts.flatMap((part) => part.mutants), left = mutants.map(name).filter((fault) => !placed.includes(fault));
  if (left.length) parts.push({cases: cases.map(name), mutants: left, findings: []}); // new faults: any case may refuse them
  return parts;
}

const text = (from, {cases, mutants, findings}) => `import * as all from ${JSON.stringify(from)};
export * from ${JSON.stringify(from)};
const named = (list, names) => names.map((name) => list.find((one) => one.name === name));
export const cases = named(all.cases, ${JSON.stringify(cases)});
export const mutants = named(all.mutants, ${JSON.stringify(mutants)});
export const findings = named(all.findings, ${JSON.stringify(findings)}).map((one) => ({...one, cases: ${JSON.stringify(cases)}}));
`;

// merge returns one receipt for the parts, or refuses.
export function merge({cases, mutants, findings = []}, spec, digest, parts) {
  const pins = ({source, proof, input_sha256}) => JSON.stringify([source, proof.engine_sha256, proof.primitives, input_sha256]);
  const need = (good, why) => { if (!good) throw new Refusal(why); };
  need(parts.length, "there are no parts");
  for (const part of parts) {
    need(part.status === "holds" && !part.strict, `a part is ${part.status}${part.strict ? ", strictly" : ""}`);
    need(pins(part) === pins(parts[0]), "the parts are of different sources or tools");
    need(Object.entries(part.proof.spec_files_sha256).some(([file, was]) => path.basename(file) === path.basename(spec) && was === digest), `a part is not of ${spec} as it is here`);
  }
  // The files of the specification have to be the same in every part. The parts
  // themselves, and this tool, are no files of it.
  const files = {};
  for (const [file, was] of parts.flatMap((part) => Object.entries(part.proof.spec_files_sha256))) {
    if (file.startsWith("..") || file === "shard.mjs") continue;
    need((files[file] ??= was) === was, `the parts used different copies of ${file}`);
  }
  const held = new Map(parts.flatMap((part) => part.cases).filter((one) => one.status === "holds").map((one) => [one.case, one]));
  // Shares of a case stand for it when all are there and between them they got to
  // everything the case has to reach.
  for (const {name: whole, reach = []} of cases) {
    const shares = [...held.values()].filter((one) => SHARE.exec(one.case)?.[1] === whole), of = Number(SHARE.exec(shares[0]?.case)?.[3]);
    if (held.has(whole) || !shares.length || shares.length !== of || shares.some((one) => Number(SHARE.exec(one.case)[3]) !== of) || !reach.every((what) => shares.some((one) => one.reached[what]))) continue;
    held.set(whole, {case: whole, status: "holds", shares});
  }
  const refused = new Map(parts.flatMap((part) => part.mutants ?? []).filter((one) => one.refused).map((one) => [one.name, one]));
  const known = new Map(parts.flatMap((part) => part.findings ?? []).map((one) => [`${one.name} (${one.case})`, one])), due = findings.flatMap((one) => one.cases.map((setup) => `${one.name} (${setup})`));
  const missing = [...cases.map(name).filter((one) => !held.has(one)), ...mutants.map(name).filter((one) => !refused.has(one)), ...due.filter((one) => !known.has(one))];
  need(!missing.length, `no part covers: ${missing.join(", ")}`);
  const {schema, strict, source, proof, input_sha256, inputs, boundaries} = parts[0];
  return {schema, status: "holds", strict, source, proof: {...proof, spec, spec_sha256: digest, spec_files_sha256: files}, input_sha256, inputs, boundaries, cases: cases.map((one) => held.get(one.name)), mutants: mutants.map((one) => refused.get(one.name)), findings: due.map((one) => known.get(one)), bound: Object.assign({}, ...parts.map((part) => part.bound))};
}

// Share 0 also gets the faults that name this case alone. If one can only be
// refused by an order of another share, share 0 says MISSED, and never holds.
const shareText = (from, tool, setup, number, of) => `import * as all from ${JSON.stringify(from)};
import {share} from ${JSON.stringify(tool)};
export * from ${JSON.stringify(from)};
export const cases = all.cases.filter((one) => one.name === ${JSON.stringify(setup)}).map((one) => ({...one, name: \`\${one.name} [share ${number} of ${of}]\`, reach: []}));
export const world = (...given) => share(all.world, ${number}, ${of})(...given);
export const mutants = ${number ? "[]" : `all.mutants.filter((one) => one.cases?.length === 1 && one.cases[0] === ${JSON.stringify(setup)}).map((one) => ({...one, cases: undefined}))`}, findings = [];
`;

async function main([what, ...args]) {
  const {values: {by, to, out, faults, case: setup, of}, positionals: [file, ...receipts]} = parseArgs({args, allowPositionals: true, options: {by: {type: "string"}, to: {type: "string"}, out: {type: "string"}, faults: {type: "string", default: "5"}, case: {type: "string"}, of: {type: "string"}}});
  const read = (one) => JSON.parse(readFileSync(one, "utf8"));
  if (!file || !{split: by && to && Number(faults) > 0, orders: setup && to && Number(of) > 1, merge: out}[what]) throw new Refusal("usage: node shard.mjs split SPEC.mjs --by OLD_RECEIPT.json --to NEW_DIR [--faults 5] | orders SPEC.mjs --case NAME --of 8 --to NEW_DIR | merge SPEC.mjs --out NEW_FILE.json RECEIPT.json...");
  const at = path.resolve(file), spec = await import(pathToFileURL(at));
  if (what === "merge") {
    const whole = merge(spec, path.relative(import.meta.dirname, at), sha256(readFileSync(at)), receipts.map(read));
    whole.parts = receipts.map((one) => ({file: path.basename(one), sha256: sha256(readFileSync(one))}));
    writeFileSync(out, `${JSON.stringify(whole, null, 2)}\n`, {flag: "wx"});
    console.log(`holds: ${whole.cases.length} cases, ${whole.mutants.length} faults refused, from ${receipts.length} parts`);
    return;
  }
  mkdirSync(to); // never over older parts
  const from = path.relative(path.resolve(to), at);
  if (what === "orders") {
    if (!spec.cases.some((one) => one.name === setup)) throw new Refusal(`there is no case ${setup}`);
    for (let i = 0; i < Number(of); i += 1) writeFileSync(path.join(to, `${path.basename(file, ".mjs")}-share-${i}.mjs`), shareText(from, path.relative(path.resolve(to), import.meta.filename), setup, i, Number(of)));
    return;
  }
  split(spec, read(by), Number(faults)).forEach((part, i) => {
    writeFileSync(path.join(to, `${path.basename(file, ".mjs")}-${i + 1}.mjs`), text(from, part));
    console.log(`${i + 1}  ${part.cases.join(", ")}: ${part.mutants.length} faults`);
  });
}

if (import.meta.main) {
  try {
    await main(process.argv.slice(2));
  } catch (error) {
    console.error(error instanceof Refusal ? `no verdict: ${error.message}` : error.stack);
    process.exitCode = 2;
  }
}
