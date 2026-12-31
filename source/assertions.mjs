// Shows which assertions of an application's browser tests a proof covers, and
// what stays with the browser. It refuses if a test changed or an assertion in
// the mapped range is missing from the map, and counts nothing whose proof did
// not hold at the same commit.
//
//   node assertions.mjs MAP.json --repo DIR --commit SHA RECEIPT.json...
import {readFileSync} from "node:fs";
import path from "node:path";
import {parseArgs} from "node:util";
import {Refusal, fromGit} from "./bind.mjs";

function main() {
  const {values: {repo, commit}, positionals: [map, ...files]} = parseArgs({allowPositionals: true, options: {repo: {type: "string"}, commit: {type: "string"}}});
  if (!map || !repo || !commit || !files.length) throw new Refusal("usage: node assertions.mjs MAP.json --repo DIR --commit SHA RECEIPT.json...");
  const holds = new Set();
  for (const file of files) {
    const receipt = JSON.parse(readFileSync(file, "utf8"));
    if (receipt.status !== "holds" || receipt.source.commit !== commit) throw new Refusal(`${file} is ${receipt.status} at ${receipt.source.commit}`);
    holds.add(path.basename(receipt.proof.spec, ".mjs"));
  }
  const count = {"proved": 0, "state proved, rest stays": 0, "stays": 0};
  for (const test of JSON.parse(readFileSync(map, "utf8"))) {
    const source = fromGit(repo, commit, test.file);
    if (source.blob !== test.blob) throw new Refusal(`${test.file} is ${source.blob}, the map is for ${test.blob}`);
    const lines = source.text.split("\n"), entries = new Map(test.entries.map((entry) => [entry.line, entry]));
    console.log(test.file);
    let role = ""; // of a feature step; And and But take the one before
    for (let line = test.from; line <= test.to; line += 1) {
      const entry = entries.get(line), text = lines[line - 1];
      role = /^\s*(Scenario|Given|When|Then)\b/.exec(text)?.[1] ?? role;
      if (![test.assertion].flat().some((form) => text.includes(form)) || (test.only && role !== test.only)) {
        if (entry) throw new Refusal(`line ${line} is not an assertion`);
        continue;
      }
      if (!entry || !text.includes(entry.says)) throw new Refusal(`line ${line} is not in the map: ${text.trim()}`);
      if (!entry.proof && !entry.stays) throw new Refusal(`line ${line} has neither a proof nor a reason to stay`);
      if (entry.proof && !holds.has(entry.proof)) throw new Refusal(`line ${line} needs the ${entry.proof} proof`);
      entries.delete(line);
      const verdict = !entry.proof ? "stays" : entry.stays ? "state proved, rest stays" : "proved";
      count[verdict] += 1;
      console.log(`  ${line}  ${verdict}${entry.proof ? ` (${entry.proof})` : ""}: ${entry.says}${entry.stays ? `\n         stays: ${entry.stays}` : ""}${entry.note ? `\n         note: ${entry.note}` : ""}`);
    }
    if (entries.size) throw new Refusal(`the map names lines outside ${test.from} to ${test.to}`);
  }
  console.log(Object.entries(count).map(([verdict, n]) => `${n} ${verdict}`).join(", "));
}

try {
  main();
} catch (error) {
  console.error(`no verdict: ${error instanceof Refusal ? error.message : error.stack}`);
  process.exitCode = 2;
}
