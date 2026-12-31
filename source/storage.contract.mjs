// The promises of storage.mjs as cases. Each runs against the contract here, in every
// order it allows, and in UIProof's own producer check against a real engine, in a
// page of its own origin. An application that uses UIProof runs neither.
//
// A case is a list of phases with a reload between them. A phase gets the storage of
// its page and the help below, and returns plain data. Whatever the order, the
// answers have to be the expected ones.
export const help = (indexedDB, later) => {
  const ask = (request) => new Promise((resolve, reject) => { request.onsuccess = () => resolve(request.result); request.onerror = () => reject(request.error); });
  const over = (transaction) => new Promise((resolve) => { transaction.oncomplete = () => resolve("complete"); transaction.onabort = () => resolve("abort"); });
  const open = async (heard = []) => {
    const request = indexedDB.open("cases", 1);
    request.onupgradeneeded = () => { heard.push(`upgrade ${request.result.objectStoreNames.contains("box")}`); request.result.createObjectStore("box"); };
    const db = await ask(request);
    heard.push(`open ${db.objectStoreNames.contains("box")}`);
    return db;
  };
  const put = async (db, value, id) => { const transaction = db.transaction("box", "readwrite"); transaction.objectStore("box").put(value, id); return over(transaction); };
  const get = (db, id) => ask(db.transaction("box").objectStore("box").get(id));
  const thrown = (run) => { try { run(); return "nothing"; } catch (error) { return error.name; } };
  return {ask, over, open, put, get, thrown, later};
};

export const cases = {
  "the first opening makes the stores, and a later one does not": [async (storage, {open}) => {
    const heard = [];
    await open(heard);
    await open(heard);
    return heard;
  }],
  "a value that was never put is undefined": [async (storage, {open, get}) => [await get(await open(), "none") === undefined, storage.localStorage.getItem("none")]],
  "a value is copied when it is put, and each time it is got": [async (storage, {open, over, get}) => {
    const db = await open(), value = {list: [1]}, transaction = db.transaction("box", "readwrite");
    transaction.objectStore("box").put(value, "a");
    value.list.push(2);
    await over(transaction);
    const [one, two] = [await get(db, "a"), await get(db, "a")];
    one.list.push(3);
    return [two.list, one === two];
  }],
  "a transaction sees what it wrote, and an aborted one leaves nothing": [async (storage, {open, put, ask, over, get}) => {
    const db = await open();
    await put(db, "old", "a");
    const transaction = db.transaction("box", "readwrite", {durability: "strict"}), store = transaction.objectStore("box"), end = over(transaction);
    await ask(store.put("new", "a"));
    const inside = await ask(store.get("a"));
    transaction.abort();
    return [inside, await end, transaction.error, await get(db, "a")];
  }],
  "a writer waits for an earlier writer, and reads what that one saved": [async (storage, {open, put, ask, over, get}) => {
    const db = await open(), add = async (word) => {
      const transaction = db.transaction("box", "readwrite"), store = transaction.objectStore("box"), end = over(transaction);
      const was = await ask(store.get("a"));
      store.put(`${was} ${word}`, "a");
      return end;
    };
    await put(db, "zero", "a");
    await Promise.all([add("one"), add("two"), add("three")]);
    return get(db, "a");
  }],
  "a write from an older read loses what was saved between": [async (storage, {open, put, get}) => {
    const db = await open();
    await put(db, "zero", "a");
    const [one, two] = [await get(db, "a"), await get(db, "a")];
    await put(db, `${one} one`, "a");
    await put(db, `${two} two`, "a");
    return get(db, "a");
  }],
  "a reader waits for an earlier writer": [async (storage, {open, put, get}) => {
    const db = await open();
    void put(db, "written", "a");
    return get(db, "a");
  }],
  "promise reactions of an answer still belong to the transaction": [async (storage, {open, ask, over, get}) => {
    const db = await open(), transaction = db.transaction("box", "readwrite"), store = transaction.objectStore("box"), end = over(transaction);
    const [a, b] = await Promise.all([ask(store.get("a")), ask(store.get("b"))]);
    await null;
    store.put([a === undefined, b === undefined], "c");
    return [await end, await get(db, "c")];
  }],
  "after any other wait the transaction takes no more requests": [async (storage, {open, ask, over, later, thrown}) => {
    const db = await open(), transaction = db.transaction("box", "readwrite"), store = transaction.objectStore("box"), end = over(transaction);
    await ask(store.get("a"));
    await later();
    const said = [thrown(() => store.put("late", "a")), thrown(() => store.get("a"))];
    return [said, await end];
  }],
  "a read-only transaction writes nothing": [async (storage, {open, thrown}) => {
    const db = await open(), store = db.transaction("box").objectStore("box");
    return [thrown(() => store.put("x", "a")), thrown(() => db.transaction("other"))];
  }],
  "local storage keeps strings": [async ({localStorage}) => {
    const before = localStorage.getItem("a");
    localStorage.setItem("a", 5);
    localStorage.setItem("b", null);
    const kept = [localStorage.getItem("a"), localStorage.getItem("b")];
    localStorage.removeItem("a");
    localStorage.removeItem("a");
    return [before, kept, localStorage.getItem("a")];
  }],
  "a reload keeps what was saved, and local storage": [
    async ({localStorage}, {open, put}) => { localStorage.setItem("a", "kept"); return put(await open(), {n: 1}, "a"); },
    async ({localStorage}, {open, get}) => { const heard = [], db = await open(heard); return [heard, localStorage.getItem("a"), await get(db, "a")]; },
  ],
  "a reload ends a transaction that is not over, and nothing of it stays": [
    async ({localStorage}, {open, put, ask}) => {
      const db = await open();
      await put(db, "old", "a");
      const store = db.transaction("box", "readwrite").objectStore("box");
      await ask(store.put("new", "a"));
      localStorage.setItem("seen", "yes");
      const stay = () => { store.get("a").onsuccess = stay; }; // it is never without a request
      stay();
      return "left open";
    },
    async ({localStorage}, {open, put, get}) => { const db = await open(); return [localStorage.getItem("seen"), await get(db, "a"), await put(db, "next", "a"), await get(db, "a")]; },
  ],
};

export const expected = {
  "the first opening makes the stores, and a later one does not": [["upgrade false", "open true", "open true"]],
  "a value that was never put is undefined": [[true, null]],
  "a value is copied when it is put, and each time it is got": [[[1], false]],
  "a transaction sees what it wrote, and an aborted one leaves nothing": [["new", "abort", null, "old"]],
  "a writer waits for an earlier writer, and reads what that one saved": ["zero one two three"],
  "a write from an older read loses what was saved between": ["zero two"],
  "a reader waits for an earlier writer": ["written"],
  "promise reactions of an answer still belong to the transaction": [["complete", [true, true]]],
  "after any other wait the transaction takes no more requests": [[["TransactionInactiveError", "TransactionInactiveError"], "complete"]],
  "a read-only transaction writes nothing": [["ReadOnlyError", "NotFoundError"]],
  "local storage keeps strings": [[null, ["5", "null"], null]],
  "a reload keeps what was saved, and local storage": ["complete", [["open true"], "kept", {n: 1}]],
  "a reload ends a transaction that is not over, and nothing of it stays": ["left open", ["yes", "old", "complete", "next"]],
};
