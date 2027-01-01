// Binds a proof to shipped JavaScript. Functions are taken from one exact git
// blob and run byte for byte. Nothing is rewritten, except by a named mutant.
import {execFileSync} from "node:child_process";
import {createHash} from "node:crypto";
import {readFileSync, writeSync} from "node:fs";
import path from "node:path";
import vm from "node:vm";

export const sha256 = (data) => createHash("sha256").update(data).digest("hex");

// Refusal means there is no verdict. It is never a pass and never a finding.
export class Refusal extends Error {}

// fromGit reads a file at a commit without touching any checkout.
export function fromGit(repo, commit, file) {
  const git = (...args) => execFileSync("git", ["-C", repo, ...args], {maxBuffer: 1 << 28, env: {...process.env, GIT_OPTIONAL_LOCKS: "0"}});
  if (!/^[0-9a-f]{40}$/.test(commit)) throw new Refusal("name the commit by its full id");
  return {commit, file, blob: git("rev-parse", `${commit}:${file}`).toString().trim(), text: git("cat-file", "blob", `${commit}:${file}`).toString("utf8")};
}

// fromTree reads a file as it lies in a directory. Its blob is the id git gives
// these bytes, so a receipt can be compared with a commit's.
export function fromTree(dir, file) {
  const bytes = readFileSync(path.join(dir, file));
  return {commit: "working tree", file, blob: createHash("sha1").update(`blob ${bytes.length}\0`).update(bytes).digest("hex"), text: bytes.toString("utf8")};
}

// objectId names a file or a whole directory at a commit.
export function objectId(repo, commit, file) {
  return execFileSync("git", ["-C", repo, "rev-parse", `${commit}:${file}`], {encoding: "utf8"}).trim();
}

const MANY = 10000; // refusals in one step

// Builtins a bound function may use. They are the language, not the browser.
const LANGUAGE = "({Array, Boolean, Error, Infinity, JSON, Map, Math, NaN, Number, Object, Promise, RegExp, Set, String, WeakMap, encodeURIComponent, undefined})";

// closed is a stated object. Reading or setting anything it does not have refuses.
export function closed(refuse, what, target) {
  const known = (object, name) => typeof name === "symbol" || name in object;
  return new Proxy(target, {
    get(object, name, self) { if (known(object, name)) return Reflect.get(object, name, self); throw refuse(`${what}.${name} is not stated`); },
    set(object, name, value, self) { if (known(object, name)) return Reflect.set(object, name, value, self); throw refuse(`${what}.${String(name)} is not stated`); },
  });
}

// edited applies a named edit. Its text must occur exactly once.
function edited(text, {name, edits}) {
  for (const [from, to] of edits) {
    const parts = text.split(from);
    if (parts.length !== 2) throw new Refusal(`edit ${name}: ${JSON.stringify(from)} occurs ${parts.length - 1} times, not once`);
    text = parts.join(to);
  }
  return text;
}

// Program resolves the free names of the bound functions while they run. A name
// is, in this order, a boundary the proof states, the language, a variable the
// proof tracks, a module, or a top-level declaration of the source, which is
// then bound too. Any other name refuses. A module is a whole second file that
// leaves its value on globalThis; edit.in names the one an edit is for.
export class Program {
  constructor(source, edit, modules = {}) {
    this.source = source;
    this.modules = Object.fromEntries(Object.entries(modules).map(([name, module]) => [name, edit?.in === name ? edited(module.text, edit) : module.text]));
    if (edit?.in && !modules[edit.in]) throw new Refusal(`edit ${edit.name}: there is no module ${edit.in}`);
    const text = edit && !edit.in ? edited(source.text, edit) : source.text;
    this.lines = text.split("\n");
    this.index = new Map(); // name -> the lines that declare it at the top level
    this.lines.forEach((line, i) => {
      const [, called, named] = /^(?:(?:async )?function ([\w$]+)\(|(?:const|let|var|class) ([\w$]+))/.exec(line) ?? [], name = called ?? named;
      if (name) this.index.set(name, [...this.index.get(name) ?? [], i]);
    });
    this.declared = new Set(); // variables found in the source
    this.refusals = 0;
    this.starting = new Map(); // name of a let -> what works out its first value
    this.compiled = new Map(); // name -> {make, digest, line, kind}
    this.scope = new Proxy({}, {
      has: () => true,
      get: (_, name) => name === Symbol.unscopables ? undefined : this.resolve(name),
      set: (_, name, value) => {
        if (!Object.hasOwn(this.variables, name)) throw this.refuse(`the source assigns the global ${String(name)}`);
        this.variables[name] = value;
        return true;
      },
    });
    // The source gets its own realm. Its promise jobs run, all of them, before
    // run() returns, so a step is over when run() is.
    this.realm = vm.createContext({}, {microtaskMode: "afterEvaluate"});
    this.language = vm.runInContext(LANGUAGE, this.realm);
    this.step = new vm.Script("step()");
  }

  run(action) {
    let result;
    this.realm.step = () => { result = action(); };
    this.refusals = 0;
    this.step.runInContext(this.realm);
    return result;
  }

  // enter starts a fresh world: boundaries, and no memory of the last run.
  // variables are top-level lets, with the first values the source gives them. lets
  // are more of them, by name, whose first value is worked out by the source's own
  // words when the world starts.
  enter(boundaries, variables = {}, lets = []) {
    for (const [name, value] of Object.entries(variables)) {
      const declared = `let ${name} = ${JSON.stringify(value)};`;
      if (this.declared.has(declared)) continue;
      if (this.lines.filter((line) => line === declared).length !== 1) throw this.refuse(`the source does not declare: ${declared}`);
      this.declared.add(declared);
    }
    this.variables = {...variables};
    this.boundaries = boundaries;
    this.values = new Map();
    this.refused = "";
    for (const name of lets) {
      if (!this.starting.has(name)) {
        const found = (this.index.get(name) ?? []).flatMap((i) => new RegExp(`^let ${name} = (.+);$`).exec(this.lines[i])?.[1] ?? []);
        if (found.length !== 1) throw this.refuse(`the source declares let ${name} with a value ${found.length} times, not once`);
        this.starting.set(name, vm.runInContext(`(function (scope) { with (scope) { return (${found[0]}); } })`, this.realm));
      }
      this.variables[name] = this.starting.get(name)(this.scope);
    }
  }

  refuse(why) {
    this.refused ||= why;
    // The source may catch a refusal and try again for ever, within one step. Nothing
    // can be thrown past it, so the whole run ends here, without a verdict.
    if ((this.refusals += 1) > MANY) {
      writeSync(2, `no verdict: ${this.refused} (the source went on after ${MANY} refusals in one step)\n`);
      process.exit(2);
    }
    return new Refusal(why);
  }

  resolve(name) {
    if (Object.hasOwn(this.boundaries, name)) return this.boundaries[name];
    if (Object.hasOwn(this.language, name)) return this.language[name];
    if (Object.hasOwn(this.variables, name)) return this.variables[name];
    if (this.values.has(name)) return this.values.get(name);
    if (Object.hasOwn(this.modules, name)) return this.load(name);
    if (name === "globalThis" && this.leaving) return this.leaving;
    const value = this.bind(name).make(this.scope);
    this.values.set(name, value);
    return value;
  }

  // statement runs one statement from inside a function of the source, named by
  // its first line: a handler that has no name of its own. It ends at the next
  // line that is a closing bracket at the same depth.
  statement(first) {
    if (!this.compiled.has(first)) {
      const starts = this.lines.flatMap((line, i) => line === first ? [i] : []);
      if (starts.length !== 1) throw this.refuse(`the source has the line ${JSON.stringify(first)} ${starts.length} times, not once`);
      const [start] = starts, depth = /^ */.exec(first)[0];
      let end = start;
      while (++end < this.lines.length && !(this.lines[end].startsWith(depth) && /^[}\])]/.test(this.lines[end].slice(depth.length))));
      const code = this.lines.slice(start, end + 1).join("\n"), prefix = "(function (scope) { with (scope) { ";
      try {
        const make = new vm.Script(`${prefix}${code}\n} })`, {filename: `bound:${first}`}).runInContext(this.realm);
        this.compiled.set(first, {make, kind: "statement", line: start + 1, digest: sha256(code), code, prefix: prefix.length});
      } catch (error) {
        throw this.refuse(`cannot cut ${JSON.stringify(first)} out of the source: ${error.message}`);
      }
    }
    this.compiled.get(first).make(this.scope);
  }

  // excerpt runs whole lines from inside an async function of the source, given word
  // for word; they have to be there once. It returns the promise of their end.
  excerpt(lines) {
    if (!this.compiled.has(lines)) {
      const all = `\n${this.lines.join("\n")}\n`, parts = all.split(`\n${lines}\n`);
      if (parts.length !== 2) throw this.refuse(`the source has these lines ${parts.length - 1} times, not once: ${lines.trim().split("\n")[0]}`);
      const prefix = "(function (scope) { with (scope) { return (async () => { ";
      const make = new vm.Script(`${prefix}${lines}\n})(); } })`, {filename: `bound:${lines}`}).runInContext(this.realm);
      this.compiled.set(lines, {make, kind: "excerpt", line: parts[0].split("\n").length, digest: sha256(lines), code: lines, prefix: prefix.length});
    }
    return this.compiled.get(lines).make(this.scope);
  }

  load(name) {
    const text = this.modules[name];
    if (!this.compiled.has(name)) {
      const prefix = "(function (scope) { with (scope) { ";
      const make = new vm.Script(`${prefix}${text}\n} })`, {filename: `bound:${name}`}).runInContext(this.realm);
      this.compiled.set(name, {make, kind: "module", line: 1, digest: sha256(text), code: text, prefix: prefix.length});
    }
    const left = {[name]: undefined};
    this.leaving = closed((why) => this.refuse(why), "globalThis", left);
    this.compiled.get(name).make(this.scope);
    this.leaving = null;
    this.values.set(name, left[name]);
    return left[name];
  }

  bind(name) {
    const known = this.compiled.get(name);
    if (known) return known;
    // Top-level declarations of this source start in column 0. A function ends
    // at the next line that is only a closing brace in column 0, a constant at
    // the next one that starts with a closing bracket. A wrong cut cannot parse.
    const starts = this.index.get(name) ?? [];
    if (starts.length !== 1) throw this.refuse(`${name} is declared ${starts.length} times at the top level of ${this.source.file}, and is no stated boundary`);
    const [start] = starts, first = this.lines[start];
    if (/^(let|var|class) /.test(first)) throw this.refuse(`${name} is mutable or a class; state it as a boundary`);
    const isConst = first.startsWith("const ");
    let end = start;
    if (!(isConst ? /;\s*(\/\/.*)?$/ : /\}$/).test(first)) while (++end < this.lines.length && !(isConst ? /^[}\])]/ : /^\}\s*(\/\/.*)?$/).test(this.lines[end]));
    const body = this.lines.slice(start, end + 1).join("\n");
    const code = isConst ? body.replace(/^const [\w$]+ = /, "").replace(/;\s*(\/\/.*)?$/, "") : body;
    const prefix = "(function (scope) { with (scope) { return (";
    let make;
    try {
      make = new vm.Script(`${prefix}${code}\n); } })`, {filename: `bound:${name}`}).runInContext(this.realm);
    } catch (error) {
      throw this.refuse(`cannot cut ${name} out of the source: ${error.message}`);
    }
    const bound = {make, kind: isConst ? "const" : "function", line: start + 1, digest: sha256(body), code, prefix: prefix.length};
    this.compiled.set(name, bound);
    return bound;
  }
}
