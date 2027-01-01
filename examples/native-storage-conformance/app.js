const phases0 = [
async (storage, {open}) => {
    const heard = [];
    await open(heard);
    await open(heard);
    return heard;
  }
];

const phases1 = [
async (storage, {open, get}) => [await get(await open(), "none") === undefined, storage.localStorage.getItem("none")]
];

const phases2 = [
async (storage, {open, over, get}) => {
    const db = await open(), value = {list: [1]}, transaction = db.transaction("box", "readwrite");
    transaction.objectStore("box").put(value, "a");
    value.list.push(2);
    await over(transaction);
    const [one, two] = [await get(db, "a"), await get(db, "a")];
    one.list.push(3);
    return [two.list, one === two];
  }
];

const phases3 = [
async (storage, {open, put, ask, over, get}) => {
    const db = await open();
    await put(db, "old", "a");
    const transaction = db.transaction("box", "readwrite", {durability: "strict"}), store = transaction.objectStore("box"), end = over(transaction);
    await ask(store.put("new", "a"));
    const inside = await ask(store.get("a"));
    transaction.abort();
    return [inside, await end, transaction.error, await get(db, "a")];
  }
];

const phases4 = [
async (storage, {open, put, ask, over, get}) => {
    const db = await open(), add = async (word) => {
      const transaction = db.transaction("box", "readwrite"), store = transaction.objectStore("box"), end = over(transaction);
      const was = await ask(store.get("a"));
      store.put(`${was} ${word}`, "a");
      return end;
    };
    await put(db, "zero", "a");
    await Promise.all([add("one"), add("two"), add("three")]);
    return get(db, "a");
  }
];

const phases5 = [
async (storage, {open, put, get}) => {
    const db = await open();
    await put(db, "zero", "a");
    const [one, two] = [await get(db, "a"), await get(db, "a")];
    await put(db, `${one} one`, "a");
    await put(db, `${two} two`, "a");
    return get(db, "a");
  }
];

const phases6 = [
async (storage, {open, put, get}) => {
    const db = await open();
    void put(db, "written", "a");
    return get(db, "a");
  }
];

const phases7 = [
async (storage, {open, ask, over, get}) => {
    const db = await open(), transaction = db.transaction("box", "readwrite"), store = transaction.objectStore("box"), end = over(transaction);
    const [a, b] = await Promise.all([ask(store.get("a")), ask(store.get("b"))]);
    await null;
    store.put([a === undefined, b === undefined], "c");
    return [await end, await get(db, "c")];
  }
];

const phases8 = [
async (storage, {open, ask, over, later, thrown}) => {
    const db = await open(), transaction = db.transaction("box", "readwrite"), store = transaction.objectStore("box"), end = over(transaction);
    await ask(store.get("a"));
    await later();
    const said = [thrown(() => store.put("late", "a")), thrown(() => store.get("a"))];
    return [said, await end];
  }
];

const phases9 = [
async (storage, {open, thrown}) => {
    const db = await open(), store = db.transaction("box").objectStore("box");
    return [thrown(() => store.put("x", "a")), thrown(() => db.transaction("other"))];
  }
];

const phases10 = [
async ({localStorage}) => {
    const before = localStorage.getItem("a");
    localStorage.setItem("a", 5);
    localStorage.setItem("b", null);
    const kept = [localStorage.getItem("a"), localStorage.getItem("b")];
    localStorage.removeItem("a");
    localStorage.removeItem("a");
    return [before, kept, localStorage.getItem("a")];
  }
];

const phases11 = [
async ({localStorage}, {open, put}) => { localStorage.setItem("a", "kept"); return put(await open(), {n: 1}, "a"); },
async ({localStorage}, {open, get}) => { const heard = [], db = await open(heard); return [heard, localStorage.getItem("a"), await get(db, "a")]; }
];

const phases12 = [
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
async ({localStorage}, {open, put, get}) => { const db = await open(); return [localStorage.getItem("seen"), await get(db, "a"), await put(db, "next", "a"), await get(db, "a")]; }
];

const help = (indexedDB, later) => {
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
async function play(phase, own, tools, tell, failed) {
  try { tell(await phase(own, tools)); } catch (error) { failed(error); }
}
