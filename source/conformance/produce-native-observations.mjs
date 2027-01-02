// Independent producer-only generator for the existing public native
// clock and Buffer observation expressions. This is a new harness, not
// the historical frozen oracle or a claim of native qualification.
import assert from "node:assert/strict";
import {readFileSync, writeFileSync} from "node:fs";
import {mock} from "node:test";
import {runInThisContext} from "node:vm";

const [clockOutput, bufferOutput] = process.argv.slice(2);
assert.equal(process.argv.length, 4);
assert.ok(clockOutput && bufferOutput && clockOutput !== bufferOutput);
const observe = (name) => runInThisContext(
  readFileSync(new URL(name, import.meta.url), "utf8"), {filename: name});
const emit = (file, value) => writeFileSync(file, JSON.stringify(value) + "\n", {flag: "wx"});

// Exact same epoch and locale as the existing native differential test.
// Node's actual mock Date delegates argument-bearing constructors and
// parsing to the native Date, and freezes Date.now/new Date()/Date().
const epoch = Date.parse("2026-01-02T03:04:05.678Z");
mock.timers.enable({apis: ["Date"], now: epoch});
try {
  const actual = observe("native-clock-observation.js");
  assert.equal(actual.now, epoch);
  assert.equal(actual.constructed, "2026-01-02T03:04:05.678Z");
  assert.equal(actual.defaultLocale, "en-US");
  assert.equal(actual.defaultTimezone, "Australia/Sydney");
  emit(clockOutput, actual);
} finally {
  mock.timers.reset();
}

// Execute the original source expression using real Node Buffer and Web
// Crypto; no expected receipt bytes are substituted.
const actual = await observe("native-buffer-observation.js");
assert.equal(actual.length, 13);
assert.equal(actual.sha256.length, 32);
emit(bufferOutput, actual);
console.log("Actual public Node clock and Buffer observations recorded.");
