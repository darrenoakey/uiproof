// Source-proof build gate for a Go application that embeds the proved JS.
// Prove from an immutable commit, then compile a private archive of that commit.
// An unsuccessful proof never starts the compiler. No browser or test suite runs.
import {spawnSync} from "node:child_process";
import {existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync} from "node:fs";
import path from "node:path";
import {parseArgs} from "node:util";
import {fromGit, sha256} from "./bind.mjs";
import {VERSION} from "./primitives.mjs";

const usage = "node source/build.mjs SPEC.mjs [SPEC.mjs ...] --repo DIR --commit SHA --package MODULE/DIR --out NEW_DIR";
const {values: {repo, commit, package: pkg, out}, positionals} = parseArgs({allowPositionals: true, options: {
  repo: {type: "string"}, commit: {type: "string"}, package: {type: "string"}, out: {type: "string"},
}});

function build() {
  if (positionals.length === 0 || !repo || !/^[a-f0-9]{40}$/.test(commit ?? "") || !out ||
      !/^[\w-]+(?:\/[\w-]+)*$/.test(pkg ?? "")) throw new Error(usage);
  const proofs = positionals.map(name => path.resolve(name));
  if (new Set(proofs).size !== proofs.length) throw new Error("duplicate proof specification");
  const source = path.resolve(repo), result = path.resolve(out);
  mkdirSync(result); // Each attempt gets a fresh directory; never reuse a binary.
  const staged = path.join(result, "snapshot"), archive = path.join(result, "snapshot.tar");
  const candidate = path.join(result, ".application");
  const receipt = {schema: "uiproof.source-build/1", status: "no verdict", commit, package: pkg,
    gateSHA256: sha256(readFileSync(import.meta.filename)), compilerStarted: false};
  const started = performance.now(), remaining = () => Math.floor(105_000 - (performance.now() - started));
  const run = (name, args, options = {}) => {
    const timeout = remaining();
    if (timeout <= 0) throw new Error("source build timed out");
    const process = spawnSync(name, args, {stdio: "inherit", timeout, killSignal: "SIGKILL", ...options});
    if (process.error) throw process.error;
    return process.status;
  };
  const measure = (target, key, command) => {
    const began = performance.now();
    try { return command(); }
    finally { target[key] = Math.round(performance.now() - began); }
  };
  const requireSuccess = (code, what) => { if (code !== 0) throw new Error(`${what}: exit ${code}`); };
  try {
    const assets = new Map(), multi = proofs.length > 1;
    if (multi) receipt.proofs = [];
    for (const [i, proof] of proofs.entries()) {
      const prefix = multi ? `proof-${i + 1}-` : "";
      const entry = multi ? {spec: path.basename(proof), status: "no verdict"} : receipt;
      if (multi) receipt.proofs.push(entry);
      const checkFile = `${prefix}source-check.json`, proofFile = `${prefix}source-proof.json`;
      const command = [path.join(import.meta.dirname, "prove.mjs"), proof, "--repo", source, "--commit", commit, "--brief"];
      // Judge the source first: an actual defect can make its fault edit inapplicable.
      const check = (key, file, ...flags) => {
        const output = path.join(result, file), code = measure(entry, key,
          () => run(process.execPath, [...command, "--out", output, ...flags]));
        if (code === 1 || code === 0) {
          const evidence = readFileSync(output);
          entry.proofSHA256 = sha256(evidence);
          if (multi) entry.receipt = file;
          if (code === 0) return JSON.parse(evidence);
          receipt.status = entry.status = "violated";
          return null;
        }
        requireSuccess(code, "source proof");
      };
      const baseline = check("sourceCheckMs", checkFile);
      if (!baseline) return 1;
      const checked = check("controlsMs", proofFile, "--mutants");
      if (!checked) return 1;
      if (checked.status !== "holds" || checked.source.commit !== commit || checked.proof.primitives !== VERSION ||
          JSON.stringify(checked.source) !== JSON.stringify(baseline.source) ||
          JSON.stringify(checked.proof) !== JSON.stringify(baseline.proof) ||
          !checked.cases?.length || checked.cases.some(c => c.status !== "holds" || !c.paths) ||
          !checked.mutants?.length || checked.mutants.some(m => !m.refused)) throw new Error("source proof receipt is not a complete pass");
      if (multi) entry.status = "holds";
      entry.source = checked.source;
      receipt.primitives = VERSION;
      for (const record of [checked.source, ...checked.source.modules]) {
        const asset = path.resolve(staged, record.file);
        if (!asset.startsWith(staged + path.sep)) throw new Error("proved asset is outside the snapshot");
        const exact = fromGit(source, commit, record.file);
        if (exact.blob !== record.blob || sha256(exact.text) !== record.sha256) throw new Error("proof and git source differ");
        const previous = assets.get(asset);
        if (previous && previous !== record.sha256) throw new Error("proofs disagree about source bytes");
        assets.set(asset, record.sha256);
      }
    }

    mkdirSync(staged);
    requireSuccess(run("git", ["-C", source, "archive", "--format=tar", `--output=${archive}`, commit]), "archive");
    requireSuccess(run("tar", ["-xf", archive, "-C", staged]), "extract");
    rmSync(archive);
    for (const [asset, digest] of assets) if (sha256(readFileSync(asset)) !== digest) throw new Error("snapshot asset differs from proved bytes");
    const work = path.join(staged, "go.work");
    receipt.precompileMs = Math.round(performance.now() - started);
    receipt.compilerStarted = true;
    requireSuccess(measure(receipt, "compileMs", () => run("go", ["build", "-mod=readonly", "-buildvcs=false", "-o", candidate, `./${pkg}`], {
      cwd: staged, env: {...process.env, GOENV: "off", GOFLAGS: "", GOWORK: existsSync(work) ? work : "off",
        GOPROXY: "off", GOSUMDB: "off", GOTOOLCHAIN: "local"},
    })), "compile");
    const artifact = readFileSync(candidate);
    for (const [asset, digest] of assets) {
      const bytes = readFileSync(asset);
      if (sha256(bytes) !== digest || !artifact.includes(bytes)) throw new Error("artifact does not contain the exact proved asset");
    }
    receipt.binarySHA256 = sha256(artifact);
    renameSync(candidate, path.join(result, "application"));
    receipt.status = "built";
    return 0;
  } catch (error) {
    receipt.problem = error.message;
    throw error;
  } finally {
    rmSync(staged, {recursive: true, force: true});
    rmSync(archive, {force: true});
    rmSync(candidate, {force: true});
    receipt.elapsedMs = Math.round(performance.now() - started);
    writeFileSync(path.join(result, "build-receipt.json"), `${JSON.stringify(receipt, null, 2)}\n`, {flag: "wx"});
    console.log(`${receipt.status}: ${commit} (compiler started: ${receipt.compilerStarted})`);
  }
}

try {
  process.exitCode = build();
} catch (error) {
  console.error(error.message);
  process.exitCode = 2;
}
