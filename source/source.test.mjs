import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from "node:fs";
import os from "node:os";
import path from "node:path";
import {test} from "node:test";
import {Program, Refusal, fromTree, sha256} from "./bind.mjs";
import {cases, expected, modelRefusals} from "./contract.mjs";
import {Queue, explore} from "./explore.mjs";
import {create} from "./primitives.mjs";
import {merge, share, split} from "./shard.mjs";
import * as storage from "./storage.mjs";
import {cases as storageCases, expected as storageExpected, help as storageHelp} from "./storage.contract.mjs";
import {closure, vendored} from "./vendor.mjs";

const program = (text, edit) => new Program({file: "t.js", text}, edit);
const limits = () => ({maxPaths: 1000, late: () => false});

test("the primitive contract keeps its own promises", async () => {
  assert.deepEqual(Object.keys(cases), Object.keys(expected));
  assert.ok(Object.keys(modelRefusals).every((name) => Object.hasOwn(cases, name)));
  for (const [name, run] of Object.entries(cases)) {
    const due = [], host = create(undefined, [], {closes: (tell) => due.push(tell)});
    const later = () => { for (const tell of due.splice(0)) tell(); };
    const observe = async () => run(host.document, host.root(), host.abortController(false), host.MutationObserver, host.Option, later, host.edit, () => {});
    if (Object.hasOwn(modelRefusals, name)) {
      // The same strict actual browser observation remains enrolled there;
      // this portable model must produce no verdict for that transition.
      await assert.rejects(observe, (error) => error instanceof Refusal && error.message === modelRefusals[name], name);
    } else {
      assert.deepEqual(await observe(), expected[name], name);
    }
  }
});

test("enabling an option in an all-disabled select is refused before state changes", () => {
  const message = Object.values(modelRefusals)[0];
  for (const enable of [(option) => { option.disabled = false; }, (option) => option.removeAttribute("disabled")]) {
    const host = create(), root = host.root();
    root.innerHTML = '<select><option disabled value="x">X</option><option disabled value="y">Y</option></select>';
    const select = root.firstElementChild, [x,y] = [...select.options];
    assert.deepEqual([x.disabled,y.disabled,select.value,select.querySelector("option:checked")], [true,true,"",null]);
    assert.throws(() => enable(y), (error) => error instanceof Refusal && error.message === message);
    assert.deepEqual([x.disabled,y.disabled,select.value,select.querySelector("option:checked")], [true,true,"",null]);
  }
});

test("the contract refuses what a browser does otherwise, or what nobody has asked one", () => {
  const host = create(), root = host.root(), select = host.document.createElement("select"), dialog = host.document.createElement("dialog");
  root.append(select, dialog);
  select.append(new host.Option("A", "a"));
  for (const wrong of [
    () => select.options.map, () => select.options.item, () => { select.options.length = 0; }, () => root.options, () => root.text, () => root.onclose,
    () => new host.Option("A"), () => new host.Option("A", 1), () => new host.Option("A", "a", true),
    () => { root.innerHTML = `<select><optgroup disabled></optgroup></select>`; },
    () => { root.innerHTML = `<select><div></div></select>`; },
    () => root.setAttribute("disabled", ""),
    () => { root.placeholder = "not a field"; },
    () => root.placeholder,
    () => { const input = host.document.createElement("input"); input.placeholder = 123; },
    () => { root.innerHTML = '<input PLACEHOLDER="wrong">'; },
    () => { const area = host.document.createElement("textarea"); area.setAttribute("PLACEHOLDER","wrong"); },
    () => { const input = host.document.createElement("input"); input.placeholder = "true"; input.matches("[PLACEHOLDER]"); },
    () => { root.innerHTML = '<div PLACEHOLDER="wrong"></div>'; },
    () => root.setAttribute("PLACEHOLDER","wrong"),
    () => root.getAttribute("PLACEHOLDER"),
    () => root.querySelector("[PLACEHOLDER]"),
    () => root.outerHTML, () => { host.document.createElement("p").outerHTML = "<b></b>"; }, () => root.cloneNode(), () => root.cloneNode(false), () => select.cloneNode(true), () => dialog.cloneNode(true), () => { const styled = host.document.createElement("p"); styled.style.minHeight = "1px"; styled.cloneNode(true); },
    () => root.onsubmit, () => root.readOnly, () => select.readOnly, () => root.insertAdjacentHTML("afterbegin", "x"), () => host.document.createElement("p").insertAdjacentHTML("beforebegin", "x"),
    () => { root.innerHTML = "<textarea>\nx</textarea>"; },
    () => { root.innerHTML = `<form><button>x</button></form>`; root.children[0].children[0].click(); },
    ...["<input required>", `<input type="number" min="1" value="0">`].map((field) => () => { root.innerHTML = `<form>${field}<button>x</button></form>`; root.children[0].onsubmit = (event) => event.preventDefault(); root.children[0].children[1].click(); }),
    () => { root.innerHTML = `<button popovertarget="m">x</button><div popover="manual" id="m"></div>`; root.children[0].click(); },
    () => { root.innerHTML = `<button popovertarget="m">x</button><div popover id="m"></div>`; root.children[1].addEventListener("toggle", () => {}); root.children[0].click(); },
    () => { root.innerHTML = `<button popovertarget="m">x</button><button popovertarget="n">x</button><div popover id="m"></div><div popover id="n"></div>`; root.children[0].click(); root.children[1].click(); },
    () => root.children[2].remove(),
    () => { root.innerHTML = `<select multiple><option value="a" disabled>A</option></select>`; },
    () => { root.innerHTML = `<select size="2"><option value="a" disabled>A</option></select>`; },
    () => { root.innerHTML = `<select MULTIPLE><option value="a" disabled>A</option></select>`; },
    () => { root.innerHTML = `<select SIZE="2"><option value="a" disabled>A</option></select>`; },
    () => { const select = host.document.createElement("select"); select.setAttribute("MULTIPLE", ""); select.append(new host.Option("A", "a")); select.options[0].disabled = true; },
    () => { const select = host.document.createElement("select"); select.setAttribute("SIZE", "2"); select.append(new host.Option("A", "a")); select.options[0].setAttribute("disabled", ""); },
    () => { const option = new host.Option("A", "a"); option.disabled = true; option.matches("[DISABLED]"); },
    () => { root.innerHTML = `<select><option value="a">A</option><option value="b" disabled>B</option></select>`; const select = root.firstElementChild; select.value = "missing"; select.options[1].disabled = false; },
    () => { root.innerHTML = `<select><option value="a" DISABLED>A</option></select>`; },
    () => { root.innerHTML = `<select><option value="a" disabled>A</option><option value="b">B</option></select>`; host.edit(root.firstElementChild, "a"); },
    () => { root.innerHTML = `<select><option value="a" disabled>A</option></select>`; root.firstElementChild.children[0].click(); },
  ]) assert.throws(wrong, Refusal, String(wrong));
  const heard = host.document.createElement("dialog");
  root.append(heard);
  heard.onclose = () => {};
  heard.showModal();
  assert.throws(() => heard.close(), /when a dialog tells that it closed/);
  const both = create(undefined, [], {closes() {}}), two = both.document.createElement("dialog");
  both.root().append(two);
  two.onclose = () => {};
  two.addEventListener("close", () => {});
  two.showModal();
  assert.throws(() => two.close(), /which of onclose and a close listener/);
});

test("unqualified focused-disable paths refuse rather than moving focus", () => {
  for (const use of [
    (host, root) => { root.innerHTML = '<input>'; const input = root.firstElementChild; input.focus(); input.disabled = true; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; stop.hidden = true; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; root.hidden = true; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; stop.remove(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><button type="button">Next</button>'; const [stop,next] = root.children; stop.addEventListener("blur", () => {}); stop.focus(); stop.disabled = true; next.focus(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><input>'; const [stop,input] = root.children; stop.focus(); stop.disabled = true; input.focus(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><fieldset disabled><button type="button">Next</button></fieldset>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; root.querySelector("fieldset button").focus(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><dialog><button type="button">Next</button></dialog>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; root.querySelector("dialog button").focus(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><div popover><button type="button">Next</button></div>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; root.querySelector("[popover] button").focus(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><button type="button" form="outside">Next</button>'; const [stop,next] = root.children; stop.focus(); stop.disabled = true; next.focus(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><button type="button">Next</button>'; const [stop,next] = root.children; stop.onblur = () => {}; stop.focus(); stop.disabled = true; next.focus(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><button type="button">Next</button>'; const [stop,next] = root.children; next.onfocus = () => {}; stop.focus(); stop.disabled = true; next.focus(); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.style.minHeight = "1px"; stop.disabled = true; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button><button type="button">Next</button>'; const [stop,next] = root.children; stop.focus(); stop.disabled = true; next.style.minHeight = "1px"; next.focus(); },

    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; host.dispatch(stop, "keydown", {key:"Enter"}); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; void host.document.activeElement; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; stop.disabled = false; void host.document.activeElement; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; root.addEventListener("focusout", () => {}); stop.focus(); stop.disabled = true; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; root.addEventListener("focusout", () => {}); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; stop.onblur = () => {}; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; host.document.body.addEventListener("focusout", () => {}); stop.focus(); stop.disabled = true; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; host.document.body.onfocusout = () => {}; stop.focus(); stop.disabled = true; },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; host.document.body.addEventListener("focusout", () => {}); },
    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; host.document.body.onfocusout = () => {}; },

    (host, root) => { root.innerHTML = '<button type="button">Stop</button>'; const stop = root.firstElementChild; stop.focus(); stop.disabled = true; stop.disabled = false; stop.hidden = true; },

  ]) { const host = create(undefined, ["onblur","onfocus","onfocusout","onfocusin"]); assert.throws(() => use(host, host.root()), Refusal, use.toString()); }
});

test("option value does not imply unsupported selectedness or datalist APIs", () => {
  const host = create(), root = host.root();
  root.innerHTML = '<select><option value="a">A</option></select><datalist><option value="b"></option></datalist>';
  const select = root.querySelector("select"), option = select.querySelector("option"), list = root.querySelector("datalist");
  assert.throws(() => { option.value = Symbol("bad"); }, Refusal);
  assert.throws(() => { option.value = {}; }, Refusal);
  assert.throws(() => { option.selected = false; }, Refusal);
  assert.throws(() => option.setAttribute("selected", ""), Refusal);
  assert.throws(() => option.removeAttribute("selected"), Refusal);
  for (const name of ["VALUE","Value","SELECTED","Selected"]) {
    assert.throws(() => option.getAttribute(name), Refusal);
    assert.throws(() => option.setAttribute(name, "x"), Refusal);
    assert.throws(() => option.removeAttribute(name), Refusal);
    assert.throws(() => root.querySelector("[" + name + "]"), Refusal);
    assert.throws(() => { host.root().innerHTML = "<option " + name + '="x"></option>'; }, Refusal);
  }
  assert.throws(() => list.options, Refusal);
  assert.throws(() => list.querySelector("option:checked"), Refusal);
  assert.equal(select.value, "a");
});

test("unsupported dataset spellings refuse on every property path", () => {
  const host = create(), node = host.document.createElement("div");
  for (const key of ["", "bad key", "bad-key", "bad?", "bad/", "bad\n", "ß", "constructor", "__proto__", Symbol("data")]) {
    assert.throws(() => node.dataset[key], Refusal);
    assert.throws(() => { node.dataset[key] = "x"; }, Refusal);
    assert.throws(() => { delete node.dataset[key]; }, Refusal);
    assert.throws(() => key in node.dataset, Refusal);
    assert.throws(() => Object.getOwnPropertyDescriptor(node.dataset, key), Refusal);
  }
  for (const name of ["data-", "DATA-foo", "data-Foo", "data-bad key", "data-bad?", "data-bad/", "data-bad\n", "data-constructor", "data-__proto__"]) {
    assert.throws(() => node.getAttribute(name), Refusal);
    assert.throws(() => node.setAttribute(name, "x"), Refusal);
    assert.throws(() => node.removeAttribute(name), Refusal);
  }
  assert.throws(() => Object.defineProperty(node.dataset, "theme", {value: "dark"}), Refusal);
  assert.throws(() => Object.getPrototypeOf(node.dataset), Refusal);
  assert.throws(() => Object.preventExtensions(node.dataset), Refusal);
  const empty = host.root();
  for (const selector of ["[DATA-foo]", "[data-constructor]", "div:not([data-])"]) {
    assert.throws(() => empty.querySelector(selector), Refusal);
    assert.throws(() => empty.querySelectorAll(selector), Refusal);
  }
});

test("optional empty form compatibility does not waive validation", () => {
  for (const field of [
    '<input type="datetime-local" required>',
    '<input type="datetime-local" value="2027-01-01T09:30">',
    '<input type="datetime-local" min="2027-01-01T00:00">',
    '<input type="file" accept="image/*" multiple required hidden>',
    '<select multiple><option value="a">A</option></select>',
    '<input type="email" multiple>',
  ]) {
    const host = create(), root = host.root();
    root.innerHTML = '<form>' + field + '<button>Save</button></form>';
    root.querySelector("form").onsubmit = (event) => event.preventDefault();
    assert.throws(() => root.querySelector("button").click(), Refusal, field);
  }
  const host = create(), root = host.root(), form = host.document.createElement("form");
  const file = host.element("input", {files: []}), button = host.document.createElement("button");
  file.type = "file"; form.append(file, button); root.append(form);
  form.onsubmit = (event) => event.preventDefault();
  assert.throws(() => button.click(), Refusal);
});

test("form primitives refuse constraints and unqualified activation", () => {
  for (const [html, use] of [
    ['<form><input type="url" value="not a url"><button>Save</button></form>', (root) => { root.querySelector("form").onsubmit = (event) => event.preventDefault(); root.querySelector("button").click(); }],
    ['<form><input type="email" value="not an email"><button>Save</button></form>', (root) => { root.querySelector("form").onsubmit = (event) => event.preventDefault(); root.querySelector("button").click(); }],
    ['<form><input type="number" value="1.5"><button>Save</button></form>', (root) => { root.querySelector("form").onsubmit = (event) => event.preventDefault(); root.querySelector("button").click(); }],
    ['<form><input type="date" value="2026-12-31"><button>Save</button></form>', (root) => { root.querySelector("form").onsubmit = (event) => event.preventDefault(); root.querySelector("button").click(); }],
    ['<form><input><button>Save</button></form>', (root) => { root.querySelector("input").required = true; root.querySelector("form").onsubmit = (event) => event.preventDefault(); root.querySelector("button").click(); }],
    ['<label><input type="checkbox"><span>Choice</span></label>', (root) => root.querySelector("label").click()],
    ['<label><input type="checkbox"><span>Choice</span></label>', (root) => root.querySelector("span").click()],
    ['<input type="file">', (root) => { root.querySelector("input").value = "fake.pdf"; }],

    ['', (root) => { root.innerHTML = '<form><input type="radio" name="m" form="other"></form>'; }],
    ['<form><fieldset disabled><input type="checkbox"></fieldset></form>', (root) => root.querySelector("input").click()],
    ['<input type="radio" name="m">', (root) => { root.querySelector("input").name = "new"; }],
    ['<input type="checkbox">', (root) => { const input = root.querySelector("input"); input.addEventListener("click", () => input.remove()); input.click(); }],
    ['<input type="text" disabled>', (root, host) => host.edit(root.querySelector("input"), "new")],
    ['<div hidden><input type="text"></div>', (root, host) => host.edit(root.querySelector("input"), "new")],
    ['<select><option value="old">Old</option><option hidden value="new">New</option></select>', (root, host) => host.edit(root.querySelector("select"), "new")],
    ['<select><optgroup hidden><option value="new">New</option></optgroup></select>', (root, host) => host.edit(root.querySelector("select"), "new")],
    ['<input type="checkbox">', (root) => { const input = root.querySelector("input"); input.addEventListener("click", (event) => event.isTrusted); input.click(); }],
    ['<input type="checkbox">', (root) => { const input = root.querySelector("input"); input.addEventListener("click", (event) => { event.target = root; }); input.click(); }],
    ['<input type="checkbox">', (root) => { const input = root.querySelector("input"); input.addEventListener("click", (event) => { event.currentTarget = root; }); input.click(); }],
    ['<input type="checkbox">', (root) => { const input = root.querySelector("input"); input.addEventListener("click", (event) => { event.type = "change"; }); input.click(); }],

  ]) {
    const host = create(), root = host.root();
    root.innerHTML = html;
    assert.throws(() => use(root, host), Refusal);
  }
});

test("a primitive outside the contract refuses", () => {
  for (const use of [
    ({document}) => document.createElement("div").innerHTML,
    ({document}) => { document.createElement("div").innerHTML = "<script>x</script>"; },
    ({document}) => { document.createElement("div").innerHTML = "<div onclick=\"x\"></div>"; },
    ({document}) => document.createElement("div").open,
    ({document}) => document.createElement("div").querySelector("div ~ p"),
    ({document}) => document.createElement("div").setAttribute("class", "x"),
    ({document}) => document.body.style.color,
    ({document}) => document.getElementsByName("x"),
  ]) assert.throws(() => use(create()), Refusal, use.toString());
});

// load is a two-line version of the fault class: a guard read after a wait.
const SOURCE = `let ignored = 0;
const LIMIT = 2; // a note
async function load(box) {
  const mine = ++box.newest;
  const value = await ask();
  if (box.newest !== mine) return;
  box.shown = value;
}
function touch() { return missing; }
function change() { LEAK = 1; }
`;

function loading(p) {
  return () => {
    const queue = new Queue(), box = {newest: 0, shown: 0};
    let asked = 0, presses = 0, last = 0;
    p.enter({ask: () => { const n = ++asked; return new p.language.Promise((done) => queue.add(`reply ${n}`, [["", () => { if (n === asked) last = n; done(n); }]])); }});
    return {
      queue, refused: () => p.refused, mark: () => JSON.stringify(box), before() {},
      presses: () => presses < 2 ? [{label: "press", run: () => { presses += 1; last = 0; void p.resolve("load")(box); }}] : [],
      check: () => box.shown !== last && last ? `shows ${box.shown}, not ${last}` : box.shown > 0 && !last && box.shown === asked ? "shows too much" : "",
    };
  };
}

test("every order of events is run, and a broken guard gives a shortest trace", async () => {
  const good = program(SOURCE);
  const result = await explore(good, loading(good), limits());
  assert.equal(result.violation, undefined);
  assert.equal(result.paths, 3); // press reply press reply; press press and either reply first
  const bad = program(SOURCE, {name: "m", edits: [["  if (box.newest !== mine) return;\n", ""]]});
  const {violation} = await explore(bad, loading(bad), limits());
  assert.deepEqual(violation.trace, ["press", "press", "reply 2", "reply 1"]);
});

test("a limit gives no verdict", async () => {
  const p = program(SOURCE);
  await assert.rejects(explore(p, loading(p), {...limits(), maxPaths: 2}), Refusal);
  await assert.rejects(explore(p, loading(p), {...limits(), late: () => true}), Refusal);
});

test("a rejection nobody handles is a violation", () => {
  // In its own process: the test runner claims every unhandled rejection.
  const script = `
    import {Program} from "./bind.mjs";
    import {Queue, explore} from "./explore.mjs";
    const p = new Program({file: "t.js", text: "async function load() {\\n  throw new Error('lost');\\n}\\n"});
    let pressed = 0;
    const world = () => { p.enter({}); pressed = 0; return {queue: new Queue(), refused: () => "", mark: () => "", before() {}, check: () => "", presses: () => pressed ? [] : [{label: "press", run: () => { pressed = 1; void p.resolve("load")(); }}]}; };
    console.log(JSON.stringify((await explore(p, world, {maxPaths: 9, late: () => false})).violation));`;
  const done = spawnSync(process.execPath, ["--input-type=module", "-e", script], {cwd: import.meta.dirname, encoding: "utf8"});
  assert.deepEqual(JSON.parse(done.stdout || "null"), {because: "a promise was rejected and nobody handled it: lost", trace: ["press"]}, done.stderr);
});

test("the source is bound exactly, or not at all", () => {
  const p = program(SOURCE);
  p.enter({});
  assert.equal(p.resolve("LIMIT"), 2);
  assert.throws(() => p.resolve("ignored"), /mutable/);
  assert.throws(() => p.resolve("touch")(), /missing is declared 0 times/);
  assert.throws(() => p.resolve("change")(), /assigns the global LEAK/);
  assert.match(p.refused, /mutable/); // the first refusal is kept, whatever the source catches
  assert.throws(() => p.enter({}, {ignored: 1}), /does not declare: let ignored = 1;/);
  p.enter({}, {ignored: 0});
  assert.equal(p.resolve("ignored"), 0);
  assert.throws(() => program(SOURCE, {name: "m", edits: [["no such text", ""]]}), /occurs 0 times/);
  const twice = program(`${SOURCE}function touch() { return 1; }\n`);
  twice.enter({});
  assert.throws(() => twice.resolve("touch"), /declared 2 times/);
});

test("a module runs whole, leaves only its own value, and takes its own edits", () => {
  const text = "(() => {\n  const add = (n) => n + LIMIT;\n  globalThis.Part = {add};\n})();\n";
  const load = (edit, part = text) => {
    const p = new Program({file: "t.js", text: SOURCE}, edit, {Part: {file: "part.js", text: part}});
    p.enter({});
    return p;
  };
  assert.equal(load().resolve("Part").add(1), 3);
  assert.equal(load({name: "m", in: "Part", edits: [["n + LIMIT", "n - LIMIT"]]}).resolve("Part").add(1), -1);
  assert.throws(() => load(undefined, "globalThis.Other = 1;\n").resolve("Part"), /globalThis.Other is not stated/);
  assert.throws(() => load({name: "m", in: "Nowhere", edits: []}), /no module Nowhere/);
});

test("a handler without a name is cut by its first line, and runs whole", () => {
  const text = "function wire() {\n  box.onclick = () => {\n    if (box.on) {\n      box.on = false;\n    }\n    box.pressed += 1;\n  };\n  box.other = true;\n}\n";
  const p = program(text), box = {on: true, pressed: 0};
  p.enter({box});
  p.statement("  box.onclick = () => {");
  box.onclick();
  assert.deepEqual([box.on, box.pressed, box.other], [false, 1, undefined]);
  assert.throws(() => p.statement("  box.onkey = () => {"), /0 times, not once/);
  const twice = program(text + text.replace("wire", "again"));
  twice.enter({box});
  assert.throws(() => twice.statement("  box.onclick = () => {"), /2 times, not once/);
});

test("a function goes on past a badly indented brace", () => {
  const p = program("function pick(n) {\n  if (n) {\n    return 1;\n} else if (!n) {\n return 2;\n }\n}\nfunction next() { return 3; }\n");
  p.enter({});
  assert.deepEqual([p.resolve("pick")(1), p.resolve("pick")(0), p.resolve("next")()], [1, 2, 3]);
});

test("a disabled flag is a button's, and prepend refuses what is first already", () => {
  const {document} = create(), a = document.createElement("div"), b = document.createElement("i");
  assert.throws(() => a.disabled, Refusal);
  assert.throws(() => { a.disabled = true; }, Refusal);
  a.append(b);
  assert.throws(() => a.prepend(b), Refusal);
  const stated = create().element("div", {disabled: false}); // the proof's own word for it
  stated.disabled = true;
  assert.equal(stated.disabled, true);
});

test("files as they lie in a directory have the blob git would give them", () => {
  const here = import.meta.dirname, file = "explore.mjs";
  assert.equal(fromTree(here, file).blob, spawnSync("git", ["-C", here, "hash-object", file], {encoding: "utf8"}).stdout.trim());
});

test("a vendored copy is whole, and one that was changed refuses", (t) => {
  const dir = mkdtempSync(path.join(os.tmpdir(), "uiproof-vendor-"));
  t.after(() => rmSync(dir, {recursive: true, force: true}));
  const names = ["prove.mjs", "examples/dialog.mjs"].flatMap((name) => closure(path.join(import.meta.dirname, name))).map((file) => path.relative(import.meta.dirname, file));
  assert.ok(["bind.mjs", "explore.mjs", "primitives.mjs", "vendor.mjs", "examples/dialog.mjs"].every((name) => names.includes(name)), names.join(" "));
  for (const name of names) cpSync(path.join(import.meta.dirname, name), path.join(dir, name));
  const files = Object.fromEntries(names.map((name) => [name, sha256(readFileSync(path.join(dir, name)))]));
  writeFileSync(path.join(dir, "VENDORED.json"), JSON.stringify({commit: "0123456789abcdef", files}));
  assert.equal(vendored(dir), "0123456789abcdef");
  const run = () => spawnSync(process.execPath, [path.join(dir, "prove.mjs"), path.join(dir, "examples/dialog.mjs"), "--tree", dir, "--out", path.join(dir, "../never.json")], {encoding: "utf8"});
  assert.match(run().stderr, /ENOENT.*app\.js/); // it gets as far as the application's file
  for (const change of [() => writeFileSync(path.join(dir, "examples/dialog.mjs"), "\n"), () => rmSync(path.join(dir, "examples/dialog.mjs")), () => writeFileSync(path.join(dir, "extra.mjs"), "")]) {
    change();
    assert.throws(() => vendored(dir), /was changed: /);
    const done = run();
    assert.deepEqual([done.status, /was changed: /.test(done.stderr)], [2, true]);
  }
});

test("a name is found where it is declared, and only at the top level", () => {
  const p = program("const one = 1;\nfunction two() {\n  const three = 3;\n  return three;\n}\nasync function four() { return 4; }\nconst one$ = 5;\n");
  p.enter({});
  assert.deepEqual([p.resolve("one"), p.resolve("two")(), p.resolve("one$")], [1, 3, 5]);
  assert.equal(p.bind("four").line, 6);
  assert.throws(() => p.resolve("three"), /declared 0 times/);
});

test("a proof is split without losing anything, and merged only when whole", () => {
  const spec = {cases: ["a", "b"].map((name) => ({name})), mutants: ["1", "2", "3", "new"].map((name) => ({name})), findings: [{name: "f", cases: ["a", "b"]}]};
  const old = {mutants: ["1", "2", "3"].map((name) => ({name, by: {case: "a"}}))};
  const parts = split(spec, old, 2);
  assert.deepEqual(parts, [{cases: ["a"], mutants: ["1", "2"], findings: ["f"]}, {cases: ["a"], mutants: ["3"], findings: []}, {cases: ["b"], mutants: [], findings: ["f"]}, {cases: ["a", "b"], mutants: ["new"], findings: []}]);
  const receipt = ({cases, mutants, findings}) => ({status: "holds", strict: false, source: {commit: "c"}, proof: {engine_sha256: {}, primitives: "p", spec_files_sha256: {"x/s.mjs": "d", "x/helper.mjs": "1", "../part.mjs": cases[0]}}, cases: cases.map((one) => ({case: one, status: "holds"})), mutants: mutants.map((name) => ({name, refused: true})), findings: findings.map((name) => ({name, case: cases[0]}))});
  const all = parts.map(receipt), put = (list) => merge(spec, "y/s.mjs", "d", list);
  assert.deepEqual([put(all).cases.length, put(all).mutants.length, put(all).findings.length, put(all).proof.spec], [2, 4, 2, "y/s.mjs"]);
  for (const i of [0, 1, 2, 3]) assert.throws(() => put(all.filter((_, at) => at !== i)), /no part covers/);
  assert.deepEqual(put(all).proof.spec_files_sha256, {"x/s.mjs": "d", "x/helper.mjs": "1"});
  assert.throws(() => put([]), /no parts/);
  for (const other of [{status: "no verdict"}, {strict: true}, {source: {commit: "e"}}, {proof: {...all[0].proof, spec_files_sha256: {"x/s.mjs": "other"}}}, {proof: {...all[0].proof, spec_files_sha256: {"x/s.mjs": "d", "x/helper.mjs": "2"}}}, {mutants: [{name: "1", refused: false}, {name: "2", refused: true}]}, {findings: undefined}]) assert.throws(() => put([{...all[0], ...other}, ...all.slice(1)]), Refusal);
});

test("shares of a case follow every order once, and merge only when all are there", async () => {
  // Four replies in any order, twice over: 24 * 24 orders, each with the six choices of the cut.
  const world = (seen) => () => {
    const queue = new Queue(), order = [], ask = () => { for (const n of [1, 2, 3, 4]) queue.add(`${n}`, [["", () => { if (order.push(n) === 4) ask(); if (order.length === 8) seen.push(order.join("")); }]]); };
    ask();
    return {queue, presses: () => [], refused: () => "", mark: () => order.join(""), before() {}, check: () => ""};
  };
  const empty = () => program("function none() {}\n"), run = async (make) => { const p = empty(); await explore(p, () => make(p, {}, () => {}), limits()); };
  const whole = [];
  await run(world(whole));
  assert.equal(new Set(whole).size, 576);
  const parts = await Promise.all([0, 1, 2].map(async (i) => { const seen = []; await run(share(world(seen), i, 3)); return seen; }));
  assert.deepEqual(parts.flat().toSorted(), whole.toSorted());
  assert.ok(parts.every((seen) => seen.length > 100), parts.map((seen) => seen.length).join(" "));
  const receipt = (i) => ({status: "holds", strict: false, source: {}, proof: {engine_sha256: {}, primitives: "p", spec_files_sha256: {"s.mjs": "d"}}, cases: [{case: `a [share ${i} of 3]`, status: "holds", reached: i === 1 ? {here: 1} : {}}], mutants: []});
  const put = (list, reach = ["here"]) => merge({cases: [{name: "a", reach}], mutants: []}, "s.mjs", "d", list.map(receipt));
  assert.equal(put([0, 1, 2]).cases[0].shares.length, 3);
  assert.throws(() => put([0, 1]), /no part covers: a/);
  assert.throws(() => put([0, 1, 2], ["elsewhere"]), /no part covers: a/);
});

test("the list of required tests refuses a lane that selects others", (t) => {
  const dir = mkdtempSync(path.join(os.tmpdir(), "uiproof-required-"));
  t.after(() => rmSync(dir, {recursive: true, force: true}));
  const git = (...args) => { const done = spawnSync("git", ["-C", dir, "-c", "user.name=t", "-c", "user.email=t@localhost", ...args], {encoding: "utf8"}); assert.equal(done.status, 0, done.stderr); return done.stdout.trim(); };
  git("init", "-q");
  const run = (selector, names) => {
    writeFileSync(path.join(dir, "lane.yml"), `go test ./bdd -run '${selector}' -args\n`);
    writeFileSync(path.join(dir, "list.json"), JSON.stringify({lane: {file: "lane.yml", after: "./bdd -run"}, groups: {a: "x"}, tests: {a: {need: names}}}));
    git("add", "lane.yml");
    git("commit", "-qm", "lane", "--allow-empty");
    const {status, stderr} = spawnSync(process.execPath, [path.join(import.meta.dirname, "required.mjs"), path.join(dir, "list.json"), "--repo", dir, "--commit", git("rev-parse", "HEAD")], {encoding: "utf8"});
    return [status, stderr.trim()];
  };
  const selector = "^(TestA|TestB(One|Two(X|Y)))$", names = ["TestA", "TestBOne", "TestBTwoX", "TestBTwoY"];
  assert.deepEqual(run(selector, names), [0, ""]);
  assert.deepEqual(run(selector, names.slice(1)), [2, "not in the list: TestA"]);
  assert.deepEqual(run(selector, [...names, "TestC"]), [2, "not in the lane: TestC"]);
  assert.deepEqual(run(selector, [...names, "TestA"]), [2, "twice in the list: TestA\ntwice in the list: TestA".split("\n")[0]]);
});

// ordered runs one storage case on the contract, in every order, and gives the
// different lists of answers it had.
async function ordered(phases, make = storage.page) {
  const p = program(`const phases = [\n${phases.join(",\n")}\n];\nconst help = ${storageHelp};\nasync function play(phase, own, tools, tell, failed) {\n  try { tell(await phase(own, tools)); } catch (error) { failed(error); }\n}\n`), answers = new Set();
  const world = () => {
    const kept = storage.disk(), queue = new Queue(), said = [];
    let ready = false, leave = null;
    const start = () => {
      const own = make(kept, queue, {refuse: (why) => p.refuse(why)}), at = said.length;
      ready = false;
      leave = own.leave;
      const later = () => new p.language.Promise((resolve) => { queue.callback("later", resolve); });
      p.enter({});
      void p.resolve("play")(p.resolve("phases")[at], own, p.resolve("help")(own.indexedDB, later), (value) => { said.push(structuredClone(value)); ready = true; }, (error) => { p.refuse(`the case failed: ${error?.stack ?? error}`); });
    };
    start();
    return {
      queue, refused: () => p.refused, mark: () => JSON.stringify(said), before() {},
      presses: () => ready && said.length < phases.length ? leave().map(([how, run]) => ({label: `reload${how}`, run: () => { run(); start(); }})) : [],
      // Once a phase has answered, the reload is what comes next.
      narrow: (all) => !ready ? all : said.length < phases.length ? all.filter(({label}) => label.startsWith("reload")) : [],
      check: () => { if (ready && said.length === phases.length) answers.add(JSON.stringify(said)); return ""; },
    };
  };
  const {paths} = await explore(p, world, {maxPaths: 20000, late: () => false});
  return {paths, answers: [...answers]};
}

test("the storage contract keeps its own promises, in every order", async () => {
  assert.deepEqual(Object.keys(storageCases), Object.keys(storageExpected));
  for (const [name, phases] of Object.entries(storageCases)) assert.deepEqual((await ordered(phases)).answers, [JSON.stringify(storageExpected[name])], name);
});

test("a storage that breaks a promise is noticed by a case", async (t) => {
  const dir = mkdtempSync(path.join(os.tmpdir(), "uiproof-storage-")), text = readFileSync(path.join(import.meta.dirname, "storage.mjs"), "utf8").replace('"./bind.mjs"', JSON.stringify(path.join(import.meta.dirname, "bind.mjs")));
  t.after(() => rmSync(dir, {recursive: true, force: true}));
  for (const [i, [what, from, to]] of [
    ["a put keeps the object itself", "const copy = structuredClone(value);", "const copy = value;"],
    ["writers do not wait", "if (tx.over || waits(tx)) return [];", "if (tx.over) return [];"],
    ["a transaction is active until it is over", "!gone && tx.turn === queue.turn", "!gone"],
    ["an abort keeps what was written", "() => { over(tx); events.fire(\"abort\"); }", "() => { commit(); over(tx); events.fire(\"abort\"); }"],
    ["a reload saves what was not over", "if (saved) saved.keep();", "for (const tx of mine) tx.keep();"],
    ["local storage keeps any value", "kept.local.set(key(name), String(value))", "kept.local.set(key(name), value)"],
  ].entries()) {
    assert.equal(text.split(from).length, 2, what);
    const file = path.join(dir, `${i}.mjs`);
    writeFileSync(file, text.replace(from, to));
    const broken = await import(file), noticed = [];
    for (const [name, phases] of Object.entries(storageCases)) {
      const answers = await ordered(phases, broken.page).then((one) => one.answers, (error) => [error.message]);
      if (answers.length !== 1 || answers[0] !== JSON.stringify(storageExpected[name])) noticed.push(name);
    }
    assert.ok(noticed.length, what);
  }
});

test("lines from inside an async function run as they are, once found", () => {
  const p = program("async function start() {\n  begin();\n  try {\n    box.got = await ask();\n  } catch (error) {\n    box.got = error;\n  }\n}\nlet tail = Promise.resolve(LIMIT);\nconst LIMIT = 4;\nfunction see() { tail.then((n) => { box.tail = n; }); }\n"), box = {}, lines = "  try {\n    box.got = await ask();\n  } catch (error) {\n    box.got = error;\n  }";
  p.enter({box, ask: () => 7}, {}, ["tail"]);
  p.run(() => { void p.excerpt(lines); });
  assert.equal(box.got, 7);
  p.run(() => p.resolve("see")());
  assert.equal(box.tail, 4);
  assert.equal(p.compiled.get(lines).line, 3);
  assert.throws(() => p.excerpt("  begin();\n  box();"), /0 times, not once/);
  assert.throws(() => p.enter({}, {}, ["LIMIT"]), /0 times, not once/);
});

test("a source that catches a refusal and tries again for ever ends the run without a verdict", () => {
  // In its own process, which is what ends.
  const script = `
    import {Program} from "./bind.mjs";
    const p = new Program({file: "t.js", text: "async function again() {\\n  while (true) {\\n    try { await missing(); return; } catch { }\\n  }\\n}\\n"});
    p.enter({});
    p.run(() => { void p.resolve("again")(); });
    console.log("went on");
  `;
  const {status, stdout, stderr} = spawnSync(process.execPath, ["--input-type=module", "-e", script], {cwd: import.meta.dirname, encoding: "utf8", timeout: 20000});
  assert.deepEqual([status, stdout], [2, ""]);
  assert.match(stderr, /^no verdict: missing is declared 0 times/);
});
