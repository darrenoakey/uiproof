// Puts the CLI and named specifications into an application's own tree, so that
// its build needs nothing from elsewhere.
//
//   node vendor.mjs NEW_DIR SPEC.mjs...
//
// VENDORED.json says which commit they came from and the digest of each. The CLI
// refuses to run beside one that no longer fits: a copy changed by hand is not
// what UIProof's own tests and real engines have checked.
import {execFileSync} from "node:child_process";
import {cpSync, mkdirSync, readFileSync, readdirSync, writeFileSync} from "node:fs";
import path from "node:path";
import {Refusal, sha256} from "./bind.mjs";

const NAME = "VENDORED.json";

// closure lists a file and every file it imports, all the way down.
export function closure(file, seen = new Set()) {
  if (seen.has(file)) return [...seen];
  seen.add(file);
  for (const [, to] of readFileSync(file, "utf8").matchAll(/^(?:import|export)\b[^"\n]* from "(\.[^"]+)";$/gm)) closure(path.resolve(path.dirname(file), to), seen);
  return [...seen].sort();
}

// vendored checks a copy against its VENDORED.json, and names the commit.
export function vendored(dir) {
  const {commit, files} = JSON.parse(readFileSync(path.join(dir, NAME), "utf8"));
  const here = readdirSync(dir, {recursive: true, withFileTypes: true}).filter((one) => one.isFile()).map((one) => path.relative(dir, path.join(one.parentPath, one.name))).filter((name) => name !== NAME).sort();
  const changed = [...new Set([...here, ...Object.keys(files)])].filter((name) => !here.includes(name) || sha256(readFileSync(path.join(dir, name))) !== files[name]);
  if (changed.length) throw new Refusal(`the vendored copy of ${commit.slice(0, 12)} was changed: ${changed.join(", ")}; change UIProof and vendor it again`);
  return commit;
}

function main([to, ...specs]) {
  if (!to || !specs.length) throw new Refusal("usage: node vendor.mjs NEW_DIR SPEC.mjs...");
  const here = import.meta.dirname, git = (...args) => execFileSync("git", ["-C", here, ...args], {encoding: "utf8"}).trim();
  const names = [...new Set(["prove.mjs", ...specs].flatMap((name) => closure(path.join(here, name))))].map((file) => path.relative(here, file)).sort();
  if (git("status", "--porcelain", "--", ...names)) throw new Refusal("commit these files first; a copy has to name its commit");
  mkdirSync(to); // never over an older copy
  for (const name of names) cpSync(path.join(here, name), path.join(to, name));
  writeFileSync(path.join(to, NAME), `${JSON.stringify({commit: git("rev-parse", "HEAD"), files: Object.fromEntries(names.map((name) => [name, sha256(readFileSync(path.join(here, name)))]))}, null, 2)}\n`);
  console.log(`${names.length} files: ${names.join(", ")}`);
}

if (import.meta.main) {
  try {
    main(process.argv.slice(2));
  } catch (error) {
    console.error(error instanceof Refusal ? error.message : error.stack);
    process.exitCode = 2;
  }
}
