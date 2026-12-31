import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {copyFileSync, mkdirSync, mkdtempSync, readdirSync, rmSync, symlinkSync, writeFileSync} from "node:fs";
import os from "node:os";
import path from "node:path";
import {test} from "node:test";
import {open, seal} from "./bundle.mjs";

function sealed(t) {
  const dir = mkdtempSync(path.join(os.tmpdir(), "uiproof-bundle-test-"));
  t.after(() => rmSync(dir, {recursive: true, force: true}));
  for (const name of ["run.mjs", "script.mjs", "bundle.mjs", "capacity.mjs", "engines.mjs", "package.json"]) copyFileSync(path.join(import.meta.dirname, name), path.join(dir, name));
  mkdirSync(path.join(dir, "node_modules"));
  writeFileSync(path.join(dir, "node_modules/part.js"), "1");
  return {dir, digest: seal(dir, {commit: "c", faults: []})};
}

test("an untouched bundle opens", (t) => {
  const {dir, digest} = sealed(t);
  assert.equal(open(dir, digest).commit, "c");
});

test("any difference from the sealed bundle is refused", (t) => {
  for (const change of [
    (dir) => writeFileSync(path.join(dir, "node_modules/part.js"), "2"),
    (dir) => writeFileSync(path.join(dir, "node_modules/extra.js"), "1"),
    (dir) => rmSync(path.join(dir, "node_modules/part.js")),
    (dir) => symlinkSync("part.js", path.join(dir, "node_modules/link.js")),
    (dir) => writeFileSync(path.join(dir, "manifest.json"), "{}"),
  ]) {
    const {dir, digest} = sealed(t);
    change(dir);
    assert.throws(() => open(dir, digest), undefined, change.toString());
  }
});

test("the runner refuses a wrong digest or a result inside the bundle, and writes nothing", (t) => {
  const {dir, digest} = sealed(t);
  const out = `${dir}.json`;
  for (const [args, says] of [
    [["--digest", "0".repeat(64), "--out", out], /nothing run: the bundle is/],
    [["--digest", digest, "--out", path.join(dir, "r.json")], /must not be written into the bundle/],
    [["--digest", digest], /usage/],
    [["--digest", digest, "--out", out, "--engines", "chrome"], /usage/],
  ]) {
    const done = spawnSync(process.execPath, [path.join(dir, "run.mjs"), ...args], {encoding: "utf8"});
    assert.equal(done.status, 2);
    assert.match(done.stderr, says);
  }
  assert.ok(!readdirSync(path.dirname(out)).includes(path.basename(out)));
  open(dir, digest);
});
