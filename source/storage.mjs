// The browser storage a source-bound proof may rely on, as a contract: IndexedDB
// and localStorage of one origin. Like primitives.mjs it is only the state each named
// use promises to keep, and it refuses everything else. storage.contract.mjs states
// the same promises as cases, which a real engine is asked about in UIProof's own
// producer check.
//
// Serialization. A value is copied when it is put, and again each time it is got.
//   localStorage holds strings only.
// Order. A readwrite transaction waits for every earlier one that is not over and
//   shares a store with it; so does a readonly one for an earlier writer. This is
//   across pages too. Within a transaction, requests are answered in order.
// Stale writes. A transaction takes requests only during the step that made it or
//   that answered one of its requests, with the promise reactions of that step. After
//   that a request throws. With nothing left to answer it commits by itself. So what
//   was read in one transaction may be old by the time another one writes.
// Reload. The disk stays and the page goes. A transaction that is not over leaves
//   nothing behind, or, when only its commit was still to come, all or nothing.
import {Refusal} from "./bind.mjs";

export const VERSION = "uiproof.storage/1";

// disk is what a reload keeps. Pages of one origin share it.
export const disk = () => ({databases: new Map(), local: new Map()});

const named = (name, message) => Object.assign(new Error(message), {name});

// page opens the storage of one page on a disk. What an engine may do next is put in
// the queue. commitFails(label) says whether a commit may also fail there.
export function page(kept, queue, {refuse = (why) => new Refusal(why), commitFails = () => false} = {}) {
  const mine = new Set(); // this page's transactions that are not over
  let gone = false;
  // Every promise that is given an object asks it for `then`; none of these has one.
  const closed = (what, target) => new Proxy(target, {
    get(object, name) { if (typeof name === "symbol" || Reflect.has(object, name)) return Reflect.get(object, name, object); if (name === "then") return undefined; throw refuse(`${what}.${String(name)} is not in ${VERSION}`); },
    set(object, name, value) { if (!Reflect.has(object, name)) throw refuse(`${what}.${String(name)} cannot be set in ${VERSION}`); return Reflect.set(object, name, value, object); },
  });

  // target is something with events. on<kind> and addEventListener are one list, but
  // an event may have only one listener here: a browser runs promise reactions
  // between two of them, and one step of a proof does not.
  const target = (what, kinds, members) => {
    const heard = new Map(), add = (kind, run, once) => {
      if (!kinds.includes(kind)) throw refuse(`the event ${kind} of ${what} is not in ${VERSION}`);
      if (heard.has(kind)) throw refuse(`two listeners for ${kind} of one ${what} are not in ${VERSION}`);
      heard.set(kind, {run, once});
    };
    const object = {
      addEventListener: (kind, run, options = {}) => add(kind, run, Boolean(options.once)),
      ...Object.fromEntries(kinds.map((kind) => [`on${kind}`, null])),
    };
    for (const kind of kinds) Object.defineProperty(object, `on${kind}`, {get: () => heard.get(kind)?.run ?? null, set: (run) => { heard.delete(kind); if (run) add(kind, run, false); }});
    Object.defineProperties(object, Object.getOwnPropertyDescriptors(members));
    const outside = closed(what, object);
    const fire = (kind) => { const one = heard.get(kind); if (one?.once) heard.delete(kind); one?.run({type: kind, target: outside}); };
    return {outside, fire};
  };

  const key = (value) => { if (typeof value !== "string") throw refuse(`a key that is no string is not in ${VERSION}`); return value; };
  const over = (tx) => { tx.over = true; tx.database.live.splice(tx.database.live.indexOf(tx), 1); mine.delete(tx); };
  const waits = (tx) => tx.database.live.slice(0, tx.database.live.indexOf(tx)).some((other) => (other.writes || tx.writes) && other.scope.some((name) => tx.scope.includes(name)));

  // begin makes a transaction. Its place in the queue offers what may come next.
  function begin(database, scope, writes, label, upgrade = null) {
    const tx = {database, scope, writes, label, turn: queue.turn, requests: [], written: new Map(), aborted: false, over: false, upgrade};
    const active = () => !tx.over && !tx.aborted && !gone && tx.turn === queue.turn;
    const request = (what, answer) => {
      if (!active()) throw named("TransactionInactiveError", `the transaction is not active: ${what}`);
      const state = {result: undefined, done: false};
      const {outside, fire} = target("request", ["success", "error"], {
        get result() { if (!state.done) throw named("InvalidStateError", "the request has not finished"); return state.result; },
        get error() { if (!state.done) throw named("InvalidStateError", "the request has not finished"); return null; },
      });
      tx.requests.push({what, serve: () => { state.result = answer(); state.done = true; fire("success"); }});
      return outside;
    };
    const store = (name) => {
      if (!scope.includes(name)) throw named("NotFoundError", `${name} is not in the scope of the transaction`);
      if (tx.over || tx.aborted) throw named("InvalidStateError", "the transaction is over");
      const at = (id) => `${name}\n${id}`;
      return closed("object store", {
        get: (id) => { key(id); return request(`${id} read`, () => structuredClone(tx.written.has(at(id)) ? tx.written.get(at(id)).value : database.stores.get(name).get(id))); },
        put: (value, id) => {
          key(id);
          if (!writes) throw named("ReadOnlyError", "the transaction is read-only");
          if (!active()) throw named("TransactionInactiveError", `the transaction is not active: put ${id}`);
          const copy = structuredClone(value); // as it is now
          return request(`${id} written`, () => { tx.written.set(at(id), {name, id, value: copy}); return id; });
        },
      });
    };
    const events = target("transaction", ["complete", "abort", "error"], {
      objectStore: store, get error() { return tx.error ?? null; },
      abort() {
        if (tx.over || tx.aborted) throw named("InvalidStateError", "the transaction is over");
        if (tx.requests.length) throw refuse(`an abort with requests to answer is not in ${VERSION}`);
        tx.aborted = true;
      },
    });
    const commit = () => { for (const {name, id, value} of tx.written.values()) database.stores.get(name).set(id, value); };
    tx.keep = commit;
    const next = () => {
      if (tx.over || waits(tx)) return [];
      const again = (run) => () => { tx.turn = queue.turn; offer(); run(); };
      if (tx.aborted) return [[" aborted", () => { over(tx); events.fire("abort"); }]];
      if (tx.requests.length) return [[`: ${tx.requests[0].what}`, again(() => tx.requests.shift().serve())]];
      return [
        [writes ? " saved" : " over", () => { commit(); over(tx); (tx.upgrade ?? (() => events.fire("complete")))(); }],
        ...(writes && !tx.upgrade && commitFails(label) ? [[" not saved", () => { tx.error = named("QuotaExceededError", "the disk is full"); over(tx); events.fire("abort"); }]] : []),
      ];
    };
    const offer = () => { const item = queue.add(label, []); Object.defineProperty(item, "choices", {get: next}); };
    database.live.push(tx);
    mine.add(tx);
    offer();
    return {tx, outside: events.outside, store};
  }

  let count = 0;
  const connection = (database, able) => target("database", ["versionchange"], {
    name: database.name,
    get objectStoreNames() { return closed("objectStoreNames", {contains: (name) => database.stores.has(name), length: database.stores.size}); },
    transaction(names, mode = "readonly", options = {}) {
      if (able.upgrading) throw refuse(`a transaction during an upgrade is not in ${VERSION}`);
      if (!["readonly", "readwrite"].includes(mode) || Object.keys(options).some((name) => name !== "durability")) throw refuse(`that transaction is not in ${VERSION}`);
      const scope = [names].flat();
      for (const name of scope) if (!database.stores.has(name)) throw named("NotFoundError", `there is no store ${name}`);
      return begin(database, scope, mode === "readwrite", `${mode === "readwrite" ? "write" : "read"} ${count += 1}`).outside;
    },
    createObjectStore(name) {
      if (!able.upgrading) throw named("InvalidStateError", "a store is made during an upgrade only");
      if (database.stores.has(name)) throw named("ConstraintError", `there is a store ${name}`);
      able.made.push(name);
      database.stores.set(name, new Map());
      return closed("new object store", {});
    },
    close() { throw refuse(`closing a database is not in ${VERSION}`); },
  });

  const opens = new Set();
  const indexedDB = closed("indexedDB", {
    open(name, version) {
      if (!Number.isInteger(version) || version < 1) throw refuse(`opening without a version is not in ${VERSION}`);
      const state = {result: undefined, done: false};
      const {outside, fire} = target("open request", ["success", "error", "blocked", "upgradeneeded"], {
        get result() { if (!state.done) throw named("InvalidStateError", "the request has not finished"); return state.result; },
        error: null,
      });
      if (!kept.databases.has(name)) kept.databases.set(name, {name, version: 0, stores: new Map(), live: [], opening: []});
      const database = kept.databases.get(name), turn = {}, able = {upgrading: false, made: []};
      database.opening.push(turn);
      const opened = () => { database.opening.shift(); able.upgrading = false; state.result ??= connection(database, able).outside; state.done = true; fire("success"); };
      const item = queue.add(`open ${name}`, []);
      turn.forget = () => { for (const made of able.upgrading ? able.made : []) database.stores.delete(made); if (able.upgrading) database.version = 0; database.opening.splice(database.opening.indexOf(turn), 1); };
      Object.defineProperty(item, "choices", {get: () => database.opening[0] !== turn ? [] : [["", () => {
        if (database.version === version) { opened(); return; }
        if (database.version) throw refuse(`another version of an existing database is not in ${VERSION}`);
        // The first opening of all. Its stores are there once this step's work is saved.
        able.upgrading = true;
        database.version = version;
        begin(database, [], true, `first opening of ${name}`, opened);
        state.result = connection(database, able).outside;
        state.done = true;
        fire("upgradeneeded");
      }]]});
      opens.add(turn);
      const {forget} = turn;
      turn.forget = () => { if (database.opening.includes(turn)) forget(); };
      return outside;
    },
  });

  const localStorage = closed("localStorage", {
    getItem: (name) => kept.local.get(key(name)) ?? null,
    setItem: (name, value) => { kept.local.set(key(name), String(value)); },
    removeItem: (name) => { kept.local.delete(key(name)); },
  });

  return {
    indexedDB, localStorage,
    // leave is the page going away, by a reload or for good. It lists the ways that
    // may end: each has a name and does it. Only a commit that was all that was left
    // may still happen.
    leave() {
      const last = [...mine].filter((tx) => tx.writes && !tx.upgrade && !tx.aborted && !tx.requests.length && tx.written.size && !waits(tx));
      if (last.length > 1) throw refuse(`leaving with ${last.length} commits to come is not in ${VERSION}`);
      const go = (saved) => () => {
        gone = true;
        queue.items = [];
        if (saved) saved.keep();
        for (const tx of [...mine]) over(tx);
        for (const turn of opens) turn.forget();
      };
      return last.length ? [[", the last write saved", go(last[0])], [", the last write lost", go()]] : [["", go()]];
    },
  };
}

// Another page of the same origin, as far as this one can tell: hold keeps a
// readwrite transaction open until ready() allows its end, and change reads and writes in
// one transaction. Both wait their turn like any other.
export function other(kept, queue, name, store) {
  const take = (label, serve, ready = () => true) => {
    const database = kept.databases.get(name), tx = {database, scope: [store], writes: true, over: false};
    const before = () => database.live.slice(0, database.live.indexOf(tx)).some((one) => one.scope.includes(store));
    database.live.push(tx);
    const item = queue.add(label, []);
    Object.defineProperty(item, "choices", {get: () => before() || !ready() ? [] : [["", () => { tx.over = true; database.live.splice(database.live.indexOf(tx), 1); serve(database.stores.get(store)); }]]});
  };
  return {
    hold: (ready) => take("the other page lets go", () => {}, ready),
    change: (id, make, then = () => {}) => take("the other page writes", (values) => { values.set(id, structuredClone(make(values.get(id)))); then(); }),
    // read is what a new connection would see now: what is committed, and no more.
    read: (id) => structuredClone(kept.databases.get(name)?.stores.get(store)?.get(id)),
  };
}
