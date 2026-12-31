// Runs the bound source under every order of outside events, up to stated
// bounds. The engine runs the source's own promises; what is chosen here is only
// what a browser may choose: which reply, frame, timer or press comes next. Each
// path is run from the start, so no hidden state is ever merged or lost.
import {Refusal} from "./bind.mjs";

const idle = () => new Promise((done) => setImmediate(done));

// Queue holds the callbacks and replies the source is waiting for, each with
// the owner on whose behalf it was made.
export class Queue {
  constructor() { this.items = []; this.owner = 0; this.turn = 0; } // turn counts the steps
  add(label, choices) { const item = {owner: this.owner, label, choices}; this.items.push(item); return item; }
  callback(kind, run) { return this.add(kind, [["", run]]); }
  cancel(item) { this.items = this.items.filter((other) => other !== item); }
}

function options(w) {
  const all = [
    ...w.presses().map(({label, run}) => ({label, owner: 0, run})),
    ...w.queue.items.flatMap((item) => item.choices.map(([name, run]) => ({
      label: `${item.label}${name}`, owner: item.owner, name,
      run: () => { w.queue.items.splice(w.queue.items.indexOf(item), 1); run(); },
    }))),
  ];
  return w.narrow ? w.narrow(all) : all;
}

// explore visits every path once. world() makes a fresh world: {queue,
// presses(), before(event), check(event), mark(), refused()}. check returns what
// is wrong, or ""; mark describes all the state. An optional narrow(options)
// leaves some out; the proof states that as a bound. A violation is searched again
// for a shortest one, unless any one will do. late says when to give up.
export async function explore(program, world, {maxPaths, late, any = false}) {
  const escaped = [];
  const onRejection = (error) => escaped.push(error);
  process.on("unhandledRejection", onRejection);
  const ended = []; // paths not looked at since
  let batch = 200;
  const totals = {paths: 0, events: 0, states: 0, longest: 0};

  // follow runs one path: the given choices, then the first choice each time.
  // It checks the states past the given ones, whose turn came earlier, and
  // returns the paths that branch off, or a violation.
  async function follow(given, limit) {
    if (++totals.paths > maxPaths) throw new Refusal(`more than ${maxPaths} paths`);
    if (late()) throw new Refusal(`out of time after ${totals.paths} paths`);
    const w = program.run(world), trace = [], chosen = [], branches = [];
    for (let event = null; ; ) {
      const wrong = w.check(event);
      if (w.refused()) throw new Refusal(`${w.refused()} (after: ${trace.join(", ") || "start"})`);
      if (wrong) return {violation: {because: wrong, trace}};
      if (chosen.length >= given.length) totals.states += 1;
      const next = options(w);
      totals.longest = Math.max(totals.longest, chosen.length);
      if (!next.length || chosen.length >= limit) {
        ended.push({mark: w.mark, last: w.mark(), trace});
        return (ended.length >= batch && await afterwards()) || {branches};
      }
      const at = chosen.length;
      if (at >= given.length) for (let i = next.length - 1; i > 0; i -= 1) branches.push([...chosen, i]);
      const choice = given[at] ?? 0;
      event = next[choice];
      if (!event) throw new Refusal("a path did not repeat itself");
      chosen.push(choice);
      trace.push(event.label);
      w.queue.owner = event.owner;
      w.queue.turn += 1;
      w.before(event);
      program.run(event.run);
      totals.events += 1;
    }
  }

  // afterwards looks at the ended paths once Node is idle, which is when it
  // reports rejections. Nothing else may have been left to do.
  async function afterwards() {
    const paths = ended.splice(0);
    await idle();
    for (const {mark, last, trace} of paths) if (mark() !== last) throw new Refusal(`work went on outside the proof's control (after: ${trace.join(", ")})`);
    return escaped.length ? {violation: {because: `a promise was rejected and nobody handled it: ${escaped[0]?.message}`, trace: paths.at(-1).trace}} : null;
  }

  async function search(limit) {
    escaped.length = ended.length = 0;
    for (const todo = [[]]; todo.length;) {
      const {branches, violation} = await follow(todo.pop(), limit);
      if (violation) return violation;
      todo.push(...branches);
    }
    return (await afterwards())?.violation;
  }

  try {
    const first = await search(Infinity);
    if (!first) return totals;
    if (any) return {...totals, violation: first};
    // Something is wrong. Look after every path, and find a shortest one: no
    // path of fewer events is violated once a whole limit has passed.
    batch = 1;
    for (let limit = 1; ; limit += 1) {
      const violation = await search(limit);
      if (violation) return {...totals, violation};
    }
  } finally {
    process.off("unhandledRejection", onRejection);
  }
}
