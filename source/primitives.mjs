// The browser primitives a source-bound proof may rely on, as a contract. This
// is not a DOM: it is the state each named primitive promises to keep, and it
// refuses every member, selector or argument it does not define. contract.mjs
// states the same promises as cases, which UIProof's own browser lane checks.
import {Refusal} from "./bind.mjs";

export const VERSION = "uiproof.primitives/7";
const FOLLOWING = 4, PRECEDING = 2;
const CONTROLS = ["button", "input", "textarea"], FIELDS = ["input", "textarea"]; // what takes the focus by itself

// selector compiles the part of CSS the contract covers: #id, .class, tag, *,
// [name], [name="value"], :not(...), :scope, the child and descendant
// combinators, and lists. of(element) gives an element's state.
function selector(text, of, refuse) {
  const bad = () => refuse(`selector ${text} is not in ${VERSION}`);
  const attribute = (self, name) => name.startsWith("data-") ? self.dataset[name.slice(5).replace(/-(.)/g, (_, c) => c.toUpperCase())] : name === "id" ? self.id || undefined : name === "class" ? self.classes.join(" ") : self.attributes.get(name);
  const compound = (part) => {
    const tests = [];
    let rest = part;
    while (rest) {
      const m = /^(?:\*|#([\w-]+)|\.([\w-]+)|\[([\w-]+)(?:="([^"\\]*)")?\]|:not\(([^()]+)\)|(:scope)|([a-z][a-z0-9]*))/.exec(rest);
      if (!m || (m[7] && rest !== part)) throw bad();
      const [all, id, name, attr, value, not, scope, tag] = m;
      if (id) tests.push((self) => self.id === id);
      else if (name) tests.push((self) => self.classes.includes(name));
      else if (attr) tests.push((self) => value === undefined ? attribute(self, attr) !== undefined : attribute(self, attr) === value);
      else if (not) { const inner = compound(not.trim()); tests.push((self, element, root) => !inner(self, element, root)); }
      else if (scope) tests.push((self, element, root) => element === root);
      else if (tag) tests.push((self) => self.tag === tag);
      rest = rest.slice(all.length);
    }
    return (self, element, root) => tests.every((test) => test(self, element, root));
  };
  const lists = text.split(",").map((one) => {
    const parts = one.trim().replace(/\s*>\s*/g, " > ").split(/\s+/), steps = [];
    let child = false;
    for (const part of parts) {
      if (part === ">") { if (child || !steps.length) throw bad(); child = true; continue; }
      if (!part) throw bad();
      steps.push({child, test: compound(part)});
      child = false;
    }
    if (child) throw bad();
    return steps;
  });
  const fits = (element, steps, at, root) => {
    if (!steps[at].test(of(element), element, root)) return false;
    if (!at) return true;
    for (let up = of(element).parent; up && of(up).tag; up = of(up).parent) {
      if (fits(up, steps, at - 1, root)) return true;
      if (steps[at].child) return false;
    }
    return false;
  };
  return (element, root) => lists.some((steps) => fits(element, steps, steps.length - 1, root));
}

// create returns a fresh host. host.mutations counts every call that may change
// the surface, even one that writes the value already there. own names the
// properties the source itself hangs on elements; they mean nothing to a browser.
// removalBlurs says whether a focused element that is removed hears "blur". Engines
// differ, so a source that listens for it has to be proved with both; left out, it
// refuses.
export function create(refuse = (why) => new Refusal(why), own = [], {removalBlurs} = {}) {
  const host = {mutations: 0};
  let focused = null; // the element with the focus, always a connected one
  const roots = [];
  const change = () => { host.mutations += 1; };
  const parts = new WeakMap(); // node -> its state; only elements have a tag
  const compiled = new Map();

  const closed = (what, target, writable = () => false) => new Proxy(target, {
    get(object, name, self) {
      if (typeof name === "symbol" || Reflect.has(object, name)) return Reflect.get(object, name, self);
      if (writable(name)) return undefined;
      throw refuse(`primitive ${what}.${name} is not in ${VERSION}`);
    },
    set(object, name, value, self) {
      if (!writable(name) && !Reflect.has(object, name)) throw refuse(`primitive ${what}.${String(name)} cannot be set in ${VERSION}`);
      return Reflect.set(object, name, value, self);
    },
  });

  class Node {}
  class Element extends Node {}
  class Text extends Node {}
  class Comment extends Node {}
  class DocumentFragment extends Node {}
  Object.assign(Node, {ELEMENT_NODE: 1, TEXT_NODE: 3, DOCUMENT_POSITION_PRECEDING: PRECEDING, DOCUMENT_POSITION_FOLLOWING: FOLLOWING});
  const of = (node) => {
    const found = parts.get(node);
    if (!found) throw refuse("a primitive was given something that is not a node");
    return found;
  };
  const make = (tag, Kind = Element) => {
    const raw = new Kind();
    const node = closed(Kind === Element ? "element" : "node", raw, (name) => Kind === Element ? own.includes(name) : name === "matches" || name === "classList");
    const self = {raw, tag: Kind === Element ? tag : "", kind: Kind, data: "", id: "", children: [], parent: null, attributes: new Map(), classes: [], hidden: false, listeners: [], root: false};
    parts.set(raw, self);
    parts.set(node, self);
    if (Kind !== Element) return node;
    self.classList = closed("classList", {
      add(...names) { change(); for (const name of names) if (!self.classes.includes(name)) self.classes.push(name); },
      remove(...names) { change(); self.classes = self.classes.filter((name) => !names.includes(name)); },
      contains: (name) => self.classes.includes(name),
      toggle(name, force) {
        const on = force === undefined ? !self.classes.includes(name) : Boolean(force);
        if (on) this.add(name); else this.remove(name);
        return on;
      },
    });
    const data = {};
    self.dataset = new Proxy(data, {
      get: (_, name) => data[name],
      set(_, name, value) { change(); data[name] = String(value); return true; },
      deleteProperty(_, name) { change(); return delete data[name]; },
    });
    const style = {minHeight: ""};
    self.style = closed("style", new Proxy(style, {set(_, name, value) { change(); style[name] = String(value); return true; }}));
    return node;
  };
  const words = (value) => { const node = make("", Text); of(node).data = String(value); return node; };
  const watching = new Map(); // node -> observers of its child list
  const note = (node, addedNodes, removedNodes) => {
    if (addedNodes.length || removedNodes.length) for (const observer of watching.get(node) ?? []) observer.records.push({addedNodes, removedNodes});
  };
  const detach = (child, quietly = false) => {
    // Out of the document, even to be put back elsewhere, the focus is lost.
    if (focused && path(focused).some((node) => of(node) === of(child))) {
      const was = focused, hears = of(was).listeners.some(({kind}) => kind === "blur");
      if (hears && removalBlurs === undefined) throw refuse(`whether a removed element hears "blur" is not in ${VERSION}`);
      focused = null;
      if (hears && removalBlurs) host.dispatch(was, "blur");
    }
    const self = of(child), {parent} = self;
    if (parent) of(parent).children = of(parent).children.filter((other) => other !== child);
    self.parent = null;
    if (parent && !quietly) note(parent, [], [child]);
  };
  // attach puts nodes before another, or at the end. A fragment gives its own.
  // With replacing, they take the place of everything that is there.
  const attach = (element, nodes, before = null, replacing = false) => {
    const given = nodes.flatMap((node) => typeof node === "string" ? [words(node)] : of(node).kind === DocumentFragment ? [...of(node).children] : [node]);
    for (const node of given) {
      for (let up = element; up; up = of(up).parent) if (up === node) throw refuse("a node put into itself");
      detach(node);
    }
    const gone = replacing ? [...of(element).children] : [];
    for (const child of gone) detach(child, true);
    for (const node of given) {
      of(node).parent = element;
      const list = of(element).children;
      list.splice(before ? list.indexOf(before) : list.length, 0, node);
    }
    note(element, given, gone);
  };
  const isElement = (node) => of(node).kind === Element;
  const elements = (node) => of(node).children.filter(isElement);
  const matcher = (text) => {
    if (!compiled.has(text)) compiled.set(text, selector(text, of, refuse));
    return compiled.get(text);
  };
  const below = function* (node) { for (const child of elements(node)) { yield child; yield* below(child); } };
  const text = (node) => of(node).kind === Text ? of(node).data : of(node).kind === Comment ? "" : of(node).children.map(text).join("");
  const beside = (node, by, filter = () => true) => {
    const {parent} = of(node);
    if (!parent) return null;
    const list = of(parent).children.filter(filter);
    return list[list.indexOf(node) + by] ?? null;
  };
  const path = (node) => { const up = []; for (let at = node; at; at = of(at).parent) up.unshift(at); return up; };
  const read = (get) => ({get() { return get(this); }});
  const define = (Kind, members) => { for (const [name, member] of Object.entries(members)) Object.defineProperty(Kind.prototype, name, member); };
  define(Node, {
    nodeType: read((node) => ({Element: 1, Text: 3, Comment: 8, DocumentFragment: 11})[of(node).kind.name]),
    parentNode: read((node) => of(node).parent), parentElement: read((node) => { const up = of(node).parent; return up && isElement(up) ? up : null; }),
    childNodes: read((node) => [...of(node).children]),
    firstChild: read((node) => of(node).children[0] ?? null), lastChild: read((node) => of(node).children.at(-1) ?? null),
    nextSibling: read((node) => beside(node, 1)), previousSibling: read((node) => beside(node, -1)),
    isConnected: read((node) => of(path(node)[0]).root),
    textContent: {
      get() { return text(this); },
      set(value) {
        change();
        if (of(this).kind === Text || of(this).kind === Comment) { of(this).data = String(value ?? ""); return; }
        attach(this, String(value ?? "") ? [words(value)] : [], null, true);
      },
    },
    data: {get() { return of(this).data; }, set(value) { change(); of(this).data = String(value); }},
  });
  Object.assign(Node.prototype, {
    append(...nodes) { change(); attach(this, nodes); },
    insertBefore(node, before) {
      change();
      if (before && of(before).parent !== this) throw refuse("insertBefore a node that is elsewhere");
      if (node !== before) attach(this, [node], before);
      return node;
    },
    remove() { change(); detach(this); },
    replaceWith(...nodes) {
      change();
      const {parent} = of(this);
      if (!parent || nodes.some((node) => typeof node !== "string" && of(node).parent)) throw refuse("replaceWith covers new nodes in place of an attached one");
      const next = beside(this, 1);
      detach(this);
      attach(parent, nodes, next);
    },
    after(...nodes) {
      change();
      const {parent} = of(this), next = beside(this, 1);
      if (!parent || nodes.includes(next)) throw refuse("after covers new nodes beside an attached one");
      attach(parent, nodes, next);
    },
    contains(node) { return node !== null && path(node).includes(this); },
    compareDocumentPosition(other) {
      const [a, b] = [path(this), path(other)];
      if (a[0] !== b[0] || a.includes(other) || b.includes(this)) throw refuse("compareDocumentPosition covers two separate nodes of one tree");
      const at = a.findIndex((node, i) => node !== b[i]), list = of(a[at - 1]).children;
      return list.indexOf(a[at]) < list.indexOf(b[at]) ? FOLLOWING : PRECEDING;
    },
    querySelector(wanted) { const fits = matcher(wanted); for (const node of below(this)) if (fits(node, this)) return node; return null; },
    querySelectorAll(wanted) { const fits = matcher(wanted); return [...below(this)].filter((node) => fits(node, this)); },
  });
  define(Element, {
    className: {get() { return of(this).classes.join(" "); }, set(value) { change(); of(this).classes = [...new Set(String(value).split(/\s+/).filter(Boolean))]; }},
    classList: read((node) => of(node).classList), dataset: read((node) => of(node).dataset), style: read((node) => of(node).style),
    hidden: {get() { return of(this).hidden; }, set(value) { change(); of(this).hidden = Boolean(value); }},
    // Clearing is all that is covered: parsing markup is not.
    innerHTML: {get() { throw refuse(`reading innerHTML is not in ${VERSION}`); }, set(value) { if (value !== "") throw refuse(`innerHTML with markup is not in ${VERSION}`); this.replaceChildren(); }},
    onclick: {get() { return of(this).onclick ?? null; }, set(value) { of(this).onclick = value; }},
    children: read(elements), childElementCount: read((node) => elements(node).length),
    firstElementChild: read((node) => elements(node)[0] ?? null), lastElementChild: read((node) => elements(node).at(-1) ?? null),
    nextElementSibling: read((node) => beside(node, 1, isElement)),
  });
  for (const name of ["id", "type", "title", "alt", "dateTime", "href", "target", "rel"]) define(Element, {[name]: {get() { return of(this)[name] ?? ""; }, set(value) { change(); of(this)[name] = String(value); }}});
  // A disabled button gets no click. Other elements have no such flag here.
  define(Element, {disabled: {
    get() { if (of(this).tag !== "button") throw refuse(`disabled is a button's in ${VERSION}`); return of(this).disabled ?? false; },
    set(value) {
      if (of(this).tag !== "button") throw refuse(`disabled is a button's in ${VERSION}`);
      if (value && focused && of(focused) === of(this)) throw refuse(`disabling the element with the focus is not in ${VERSION}`);
      change();
      of(this).disabled = Boolean(value);
    },
  }});
  define(Element, {
    tabIndex: {get() { return of(this).tabIndex ?? (CONTROLS.includes(of(this).tag) ? 0 : -1); }, set(value) { change(); of(this).tabIndex = Number(value); }},
    value: {
      get() { if (!FIELDS.includes(of(this).tag)) throw refuse(`value is a field's in ${VERSION}`); return of(this).value ?? ""; },
      set(value) { if (!FIELDS.includes(of(this).tag) || /\r/.test(value)) throw refuse(`that value is not in ${VERSION}`); change(); of(this).value = String(value); },
    },
  });
  // Written, never read back: a browser may give these in another form.
  for (const name of ["src", "decoding", "width", "height", "autocomplete", "required", "htmlFor", "onerror"]) define(Element, {[name]: {get() { throw refuse(`reading ${name} is not in ${VERSION}`); }, set() { change(); }}});
  const plain = (name) => { if (/^(data-|class$|id$|hidden$)/.test(name)) throw refuse(`attribute ${name} is set through its property in ${VERSION}`); return name; };
  Object.assign(Element.prototype, {
    prepend(...nodes) { change(); if (nodes.includes(of(this).children[0])) throw refuse("prepend covers nodes that are not first already"); attach(this, nodes, of(this).children[0] ?? null); },
    replaceChildren(...nodes) { change(); attach(this, nodes, null, true); },
    setAttribute(name, value) { change(); of(this).attributes.set(plain(name), String(value)); },
    removeAttribute(name) { change(); of(this).attributes.delete(plain(name)); },
    hasAttribute(name) { return this.getAttribute(name) !== null; },
    // A disabled, hidden or detached element, and one that is no control and has
    // no tabIndex, does not take the focus, and nothing happens.
    focus() {
      const self = of(this), able = CONTROLS.includes(self.tag) ? !self.disabled : self.tabIndex !== undefined;
      if (!able || !this.isConnected || path(this).some((node) => of(node).hidden) || (focused && of(focused) === self)) return;
      const was = focused;
      focused = this;
      if (was) host.dispatch(was, "blur");
      if (focused === this) host.dispatch(this, "focus");
    },
    select() { if (!FIELDS.includes(of(this).tag)) throw refuse(`select is a field's in ${VERSION}`); },
    getAttribute(name) {
      if (name.startsWith("data-")) return of(this).dataset[name.slice(5).replace(/-(.)/g, (_, c) => c.toUpperCase())] ?? null;
      return of(this).attributes.get(plain(name)) ?? null;
    },
    matches(wanted) { return matcher(wanted)(this, this); },
    closest(wanted) { const fits = matcher(wanted); for (const node of path(this).reverse()) if (isElement(node) && fits(node, this)) return node; return null; },
    click() { host.dispatch(this, "click"); },
    addEventListener(kind, listener) { of(this).listeners.push({kind, listener}); },
  });

  // For the proof, not for the source: look at the state, and press things.
  // layout gives one element members the proof states, such as measurements, in
  // place of the contract's own; no other element has any.
  host.element = (tag, layout = {}) => {
    const element = make(tag);
    for (const [name, value] of Object.entries(layout)) Object.defineProperty(of(element).raw, name, {value, writable: true, enumerable: true, configurable: true});
    return element;
  };
  host.document = closed("document", {
    createElement: (tag) => make(tag), createTextNode: words, createDocumentFragment: () => make("", DocumentFragment),
    createComment: (value) => { const node = make("", Comment); of(node).data = String(value); return node; }, hidden: false, body: make("body"),
    get activeElement() { return focused ?? host.document.body; },
    // What host.root() gave, in that order, is what the document holds.
    getElementById: (id) => { for (const root of roots) for (const node of below(root)) if (id && of(node).id === String(id)) return node; return null; },
    querySelector: (wanted) => { for (const root of roots) { const found = root.querySelector(wanted); if (found) return found; } return null; },
  });
  host.root = () => { const root = make("div"); of(root).root = true; roots.push(root); return root; };
  host.children = elements;
  host.dispatch = (element, kind, more = {}) => (kind === "click" && of(element).disabled ? [] : [
    ...(kind === "click" && of(element).onclick ? [of(element).onclick] : []),
    ...of(element).listeners.filter((entry) => entry.kind === kind).map((entry) => entry.listener),
  ]).map((listener) => listener({type: kind, target: element, stopPropagation() {}, preventDefault() {}, ...more}));
  Object.assign(host, {Node, Element, Text});
  // Records wait until the proof delivers them; a browser does so by itself.
  const observers = new Set();
  host.MutationObserver = class MutationObserver {
    records = [];
    constructor(callback) { this.callback = callback; observers.add(this); }
    observe(node, options) {
      if (JSON.stringify(options) !== '{"childList":true}') throw refuse("only the child list of one node is observed in the contract");
      watching.set(node, [...watching.get(node) ?? [], this]);
    }
    takeRecords() { return this.records.splice(0); }
    disconnect() { this.records = []; for (const [node, list] of watching) watching.set(node, list.filter((other) => other !== this)); }
  };
  host.deliverMutations = () => { for (const observer of observers) if (observer.records.length) observer.callback(observer.takeRecords()); };
  // AbortController records the abort. With inert, it promises nothing: a host
  // where cancelling has no effect at all.
  host.abortController = (inert) => class AbortController {
    #listeners = [];
    signal = closed("signal", {
      aborted: false,
      addEventListener: (kind, listener, options) => {
        if (kind !== "abort" || !options?.once) throw refuse("only a one-time abort listener is in the contract");
        this.#listeners.push(listener);
      },
      removeEventListener: (kind, listener) => { this.#listeners = this.#listeners.filter((other) => other !== listener); },
    });
    abort() {
      if (inert || this.signal.aborted) return;
      this.signal.aborted = true;
      for (const listener of this.#listeners.splice(0)) listener();
    }
  };
  return host;
}
