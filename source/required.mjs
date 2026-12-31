// Counts the browser tests an application's required CI lane selects, by what stands
// between each and a proof without a browser. It refuses when the lane selects a test
// that is not in the list, or no longer selects one that is.
//
//   node required.mjs LIST.json --repo DIR --commit SHA
//
// The groups are a judgement from reading each test's assertions. Only "staged" and
// "part" rest on a proof; the others say what would be needed, not that it will do.
import {readFileSync} from "node:fs";
import {parseArgs} from "node:util";
import {Refusal, fromGit} from "./bind.mjs";

const {values: {repo, commit}, positionals: [file]} = parseArgs({allowPositionals: true, options: {repo: {type: "string"}, commit: {type: "string"}}});
try {
  const {lane, groups, tests} = JSON.parse(readFileSync(file, "utf8")), {text} = fromGit(repo, commit, lane.file);
  const after = text.split(lane.after);
  if (after.length !== 2) throw new Refusal(`${lane.after} is in ${lane.file} ${after.length - 1} times`);
  const selected = new Set([...expand(/'\^?([^']*)'/.exec(after[1])[1].replace(/\$$/, ""))]), listed = Object.values(tests).flatMap((one) => Object.values(one).flat());
  const wrong = [...[...selected].filter((name) => !listed.includes(name)).map((name) => `not in the list: ${name}`), ...listed.filter((name) => !selected.has(name)).map((name) => `not in the lane: ${name}`), ...listed.filter((name, i) => listed.indexOf(name) !== i).map((name) => `twice in the list: ${name}`)];
  if (wrong.length) throw new Refusal(wrong.join("\n"));
  console.log(`${selected.size} required browser tests`);
  for (const [group, says] of Object.entries(groups)) {
    console.log(`${String(Object.values(tests[group]).flat().length).padStart(3)}  ${group}: ${says}`);
    for (const [need, names] of Object.entries(tests[group])) console.log(`     ${String(names.length).padStart(3)}  ${need}`);
  }
} catch (error) {
  console.error(error instanceof Refusal ? error.message : error.stack);
  process.exitCode = 2;
}

// expand lists the names of a selector made of names, "|" and groups.
function expand(pattern) {
  let at = 0;
  const choice = () => { const all = sequence(); while (pattern[at] === "|") { at += 1; all.push(...sequence()); } return all; };
  const sequence = () => {
    let made = [""];
    while (at < pattern.length && !"|)".includes(pattern[at])) {
      let next;
      if (pattern[at] === "(") { at += 1; next = choice(); if (pattern[at++] !== ")") throw new Refusal("the selector has an open group"); }
      else { const [word] = /^\w+/.exec(pattern.slice(at)) ?? []; if (!word) throw new Refusal(`the selector has ${pattern.slice(at, at + 9)}`); at += word.length; next = [word]; }
      made = made.flatMap((one) => next.map((two) => one + two));
    }
    return made;
  };
  return choice();
}
