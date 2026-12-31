// A bundle is a directory whose manifest lists every file in it by digest. The
// digest of the manifest names the whole bundle.
import {createHash} from "node:crypto";
import {lstatSync, readFileSync, readdirSync, writeFileSync} from "node:fs";
import path from "node:path";

export const MANIFEST = "manifest.json";
const SCHEMA = "uiproof.bundle/1";
const sha256 = (data) => createHash("sha256").update(data).digest("hex");

function digests(dir) {
  const files = {};
  for (const name of readdirSync(dir, {recursive: true}).map((file) => file.split(path.sep).join("/")).sort()) {
    const stat = lstatSync(path.join(dir, name));
    if (stat.isDirectory() || name === MANIFEST) continue;
    if (!stat.isFile()) throw new Error(`${name} is not a regular file`);
    files[name] = sha256(readFileSync(path.join(dir, name)));
  }
  return files;
}

// seal writes the manifest and returns the bundle's digest.
export function seal(dir, about) {
  const text = `${JSON.stringify({schema: SCHEMA, ...about, files: digests(dir)}, null, 2)}\n`;
  writeFileSync(path.join(dir, MANIFEST), text, {flag: "wx"});
  return sha256(text);
}

// open returns the manifest, or throws unless the directory holds exactly the
// files that were sealed under this digest.
export function open(dir, digest) {
  const text = readFileSync(path.join(dir, MANIFEST));
  if (sha256(text) !== digest) throw new Error(`the bundle is ${sha256(text)}, not ${digest}`);
  const manifest = JSON.parse(text);
  if (manifest.schema !== SCHEMA) throw new Error(`bundle format ${manifest.schema}, expected ${SCHEMA}`);
  const found = digests(dir);
  for (const name of new Set([...Object.keys(found), ...Object.keys(manifest.files)])) {
    if (found[name] !== manifest.files[name]) throw new Error(`${name} is missing, added or changed`);
  }
  return manifest;
}
