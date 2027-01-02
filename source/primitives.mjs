// The browser primitives a source-bound proof may rely on, as a contract. This
// is not a DOM: it is the state each named primitive promises to keep, and it
// refuses every member, selector or argument it does not define. contract.mjs
// states the same promises as cases, which UIProof's own browser lane checks.
import {Refusal} from "./bind.mjs";

export const VERSION = "uiproof.primitives/21";
const CAN_BE_DISABLED = ["button", "input", "textarea", "select"];
const complexSelectMode = (state) => [...state.attributes.keys()].some((name) => /^(?:multiple|size)$/i.test(name));
const FOLLOWING = 4, PRECEDING = 2;
// The data-* spellings in the shipped HTML are lower-case. Only a dash
// followed by a lower-case ASCII letter becomes camel case.
const dataKey = (name) => name.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
const dataAttribute = (key) => "data-" + key.replace(/[A-Z]/g, (c) => "-" + c.toLowerCase());
// The supported grammar deliberately excludes prototype properties: a real
// DOMStringMap exposes inherited members when the corresponding attribute is
// missing. This contract only promises independent attribute state.
const validDataName = (name) => typeof name === "string" && name.startsWith("data-") && name.length > 5
  && !/[^a-z0-9_.:-]/.test(name.slice(5)) && !Object.hasOwn(Object.prototype, dataKey(name));
const CONTROLS = ["button", "input", "textarea"], FIELDS = ["input", "textarea", "select"];
const CHECKABLE = ["radio", "checkbox"];
const INPUT_TYPES = ["hidden", "text", "search", "tel", "url", "email", "password", "date", "month", "week", "time", "datetime-local", "number", "range", "color", ...CHECKABLE, "file", "submit", "image", "reset", "button"];
const normalizedInputType = (type) => { const lower = (type ?? "text").toLowerCase(); return INPUT_TYPES.includes(lower) ? lower : "text"; };
const inputType = (self) => self.tag === "input" ? normalizedInputType(self.type) : "";
const checkable = (self) => CHECKABLE.includes(inputType(self)); // what takes the focus by itself

// selector compiles the part of CSS the contract covers: #id, .class, tag, *,
// [name], [name="value"], :not(...), :scope, the child and descendant
// combinators, and lists. of(element) gives an element's state.
function selector(text, of, refuse) {
  const bad = () => refuse(`selector ${text} is not in ${VERSION}`);
  const attribute = (self, name) => {
    if (/^data-/i.test(name)) {
      if (!validDataName(name)) throw bad();
      return self.dataset[dataKey(name)];
    }
    return name === "id" ? self.id || undefined : name === "class" ? self.classes.join(" ") : self.attributes.get(name);
  };
  const compound = (part) => {
    const tests = [];
    let rest = part;
    while (rest) {
      const m = /^(?:\*|#([\w-]+)|\.([\w-]+)|\[([\w-]+)(?:="([^"\\]*)")?\]|:not\(([^()]+)\)|(:scope)|([a-z][a-z0-9]*)|(:popover-open)|(:checked))/.exec(rest);
      if (!m || (m[7] && rest !== part)) throw bad();
      const [all, id, name, attr, value, not, scope, tag, popped, checked] = m;
      if (id) tests.push((self) => self.id === id);
      else if (name) tests.push((self) => self.classes.includes(name));
      else if (attr) {
        if (/^data-/i.test(attr) && !validDataName(attr)) throw bad();
        if (/^(?:value|selected|disabled|placeholder)$/i.test(attr) && attr !== attr.toLowerCase()) throw bad();
        tests.push((self) => value === undefined ? attribute(self, attr) !== undefined : attribute(self, attr) === value);
      }
      else if (not) { const inner = compound(not.trim()); tests.push((self, element, root) => !inner(self, element, root)); }
      else if (scope) tests.push((self, element, root) => element === root);
      else if (tag) tests.push((self) => self.tag === tag);
      else if (popped) tests.push((self) => Boolean(self.popped));
      else if (checked) tests.push((self, element) => {
        if (checkable(self)) { if (self.attributes.has("form")) throw bad(); return Boolean(self.checked); }
        if (self.tag !== "option") return false;
        const parent = self.parent && of(self.parent);
        const select = parent?.tag === "optgroup" ? parent.parent && of(parent.parent) : parent;
        if (select?.tag !== "select") throw bad();
        return select.chosen === element;
      });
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
// closes is given what a closed dialog has still to do: tell its listeners. A browser
// does that in a later task, when the dialog may be open again, so the proof says when.
// Left out, a dialog that anything listens to refuses to close.
export function create(refuse = (why) => new Refusal(why), own = [], {removalBlurs, closes} = {}) {
  const host = {mutations: 0};
  const dataName = (name) => {
    if (!validDataName(name)) throw refuse(`data attribute ${String(name)} is not in ${VERSION}`);
    return dataKey(name);
  };
  const datasetKey = (key) => {
    // The inverse must lead to a supported attribute and round-trip exactly.
    // Thus a hyphen followed by a lowercase letter cannot be a dataset key.
    if (typeof key !== "string" || !validDataName(dataAttribute(key)) || dataKey(dataAttribute(key)) !== key) throw refuse(`dataset name ${String(key)} is not in ${VERSION}`);
    return key;
  };
  let focused = null; // last known focused connected element
  // Disabling a focused native button can lead to a later blur at a
  // browser-dependent time. Until an explicitly supported focus command,
  // we keep its visible disabled state but do not assert a focus outcome.
  let uncertainFocus = null;
  let popped = null; // the popover that is open: no more than one here
  const roots = [];
  const activations = new Set();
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
      if (uncertainFocus && what === "element" && typeof name === "string" && /^on(?:blur|focusout|focus|focusin)$/.test(name) && parts.has(self) && observesUncertainFocus(self)) throw refuse(`observing uncertain focus through ${name} is not in ${VERSION}`);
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
    const data = Object.create(null);
    self.dataset = new Proxy(data, {
      get: (_, name) => data[datasetKey(name)],
      set(_, name, value) { const key = datasetKey(name); change(); data[key] = String(value); return true; },
      deleteProperty(_, name) { const key = datasetKey(name); change(); return delete data[key]; },
      has: (_, name) => Object.hasOwn(data, datasetKey(name)),
      getOwnPropertyDescriptor: (_, name) => Object.getOwnPropertyDescriptor(data, datasetKey(name)),
      defineProperty(_, name) { throw refuse(`defining dataset property ${String(name)} is not in ${VERSION}`); },
      getPrototypeOf() { throw refuse(`reading the dataset prototype is not in ${VERSION}`); },
      setPrototypeOf() { throw refuse(`changing the dataset prototype is not in ${VERSION}`); },
      preventExtensions() { throw refuse(`preventing dataset extensions is not in ${VERSION}`); },
    });
    const style = {minHeight: ""};
    self.style = closed("style", new Proxy(style, {set(_, name, value) { change(); self.styled = true; style[name] = String(value); return true; }}));
    return node;
  };
  const words = (value) => { const node = make("", Text); of(node).data = String(value); return node; };
  const watching = new Map(); // node -> observers of its child list
  const note = (node, addedNodes, removedNodes) => {
    if (!addedNodes.length && !removedNodes.length) return;
    const select = of(node).tag === "optgroup" ? of(node).parent : node;
    if (select && of(select).tag === "select") {
      // An option written as selected is chosen when it comes in, the last of them. A
      // select that has lost its choice, or has none, takes its first enabled option.
      // Own option disabledness is reflected; disabled optgroups are not modelled.
      const now = offered(select);
      for (const option of now) if (of(option).preselected) { of(option).preselected = false; of(select).chosen = option; }
      if (now.some((one) => of(one).attributes.has("disabled")) && complexSelectMode(of(select))) throw refuse(`disabled options of this select are not in ${VERSION}`);
      if (!now.includes(of(select).chosen)) of(select).chosen = now.find((one) => !of(one).attributes.has("disabled")) ?? null;
    }
    for (const observer of watching.get(node) ?? []) observer.records.push({addedNodes, removedNodes});
  };
  const detach = (child, quietly = false) => {
    if (activations.size && [child, ...below(child)].some((node) => checkable(of(node)))) throw refuse(`moving a checkable during activation is not in ${VERSION}`);
    if (popped && path(popped).some((node) => of(node) === of(child))) throw refuse(`removing an open popover is not in ${VERSION}`);
    // A later browser blur after disable has no modelled timing.
    if (uncertainFocus && path(uncertainFocus).some((node) => of(node) === of(child))) throw refuse(`removing an element whose focus is uncertain is not in ${VERSION}`);
    // Out of the document, even to be put back elsewhere, the focus is lost.
    if (focused && path(focused).some((node) => of(node) === of(child))) {
      const was = focused, hears = of(was).listeners.some(({kind}) => kind === "blur");
      if (of(was).tag === "button" && of(was).disabled) throw refuse(`removing a focused disabled button is not in ${VERSION}`);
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
    // A checked radio brought into a tree wins over an existing checked
    // radio in the same form/name group. Only the newly attached subtree
    // supplies winners; ordinary moves do not themselves fire input/change.
    for (const node of given) {
      const checked = [node, ...below(node)].filter((one) => inputType(of(one)) === "radio" && of(one).checked);
      for (const radio of checked) setChecked(radio, true);
    }
    note(element, given, gone);
  };
  const isElement = (node) => of(node).kind === Element;
  const elements = (node) => of(node).children.filter(isElement);
  // offered lists the options of a select, those of its groups in their place.
  const offered = (select) => elements(select).flatMap((node) => {
    const all = of(node).tag === "optgroup" ? elements(node) : [node];
    if (all.some((one) => of(one).tag !== "option")) throw refuse(`a select with more than options and groups of them is not in ${VERSION}`);
    return all;
  });
  const matcher = (text) => {
    if (!compiled.has(text)) compiled.set(text, selector(text, of, refuse));
    return compiled.get(text);
  };
  const below = function* (node) { for (const child of elements(node)) { yield child; yield* below(child); } };
  // Only ancestor-owned controls are covered. Explicit form= associations and
  // disabled fieldset rules need a separate browser contract.
  const owner = (node) => {
    if (of(node).attributes.has("form")) throw refuse(`a control of a form elsewhere is not in ${VERSION}`);
    return path(node).findLast((one) => of(one).tag === "form") ?? null;
  };
  const enabled = (node) => {
    if (path(node).some((one) => of(one).tag === "fieldset" && of(one).attributes.has("disabled"))) throw refuse(`a control under a disabled fieldset is not in ${VERSION}`);
    return !of(node).disabled;
  };
  const radioGroup = (node) => {
    const self = of(node), name = self.attributes.get("name"), form = owner(node);
    if (inputType(self) !== "radio" || !name) return [node];
    const root = path(node)[0], trees = of(root).root ? roots : [root];
    return trees.flatMap((one) => [one, ...below(one)]).filter((one) => inputType(of(one)) === "radio" && of(one).attributes.get("name") === name && owner(one) === form);
  };
  const setChecked = (node, checked) => {
    const self = of(node);
    if (!checkable(self)) throw refuse(`checked state of another input type is not in ${VERSION}`);
    if (checked && inputType(self) === "radio") {
      for (const other of radioGroup(node)) if (other !== node) of(other).checked = false;
    }
    self.checked = checked;
  };
  const text = (node) => of(node).kind === Text ? of(node).data : of(node).kind === Comment ? "" : of(node).children.map(text).join("");
  const beside = (node, by, filter = () => true) => {
    const {parent} = of(node);
    if (!parent) return null;
    const list = of(parent).children.filter(filter);
    return list[list.indexOf(node) + by] ?? null;
  };

  // decodeEntities handles the named and numeric character references that
  // appear in the application's own emitted markup. It is not a full HTML
  // tokenizer; an unsupported construct refuses.
  const decodeEntities = (value) => String(value).replace(/&(amp|lt|gt|quot|apos|nbsp|#\d+|#x[0-9a-fA-F]+);/g, (all, name) => {
    if (name === "amp") return "&";
    if (name === "lt") return "<";
    if (name === "gt") return ">";
    if (name === "quot") return '"';
    if (name === "apos") return "'";
    if (name === "nbsp") return "\u00a0";
    if (name[0] === "#") {
      const code = name[1] === "x" ? parseInt(name.slice(2), 16) : parseInt(name.slice(1), 10);
      if (Number.isFinite(code)) return String.fromCodePoint(code);
    }
    return all;
  });
  const parseHTML = (root, html) => {
    if (typeof html !== "string") throw refuse(`innerHTML with markup is not in ${VERSION}`);
    attach(root, [], null, true);
    if (html === "") return;
    const stack = [root];
    let at = 0;
    const top = () => stack[stack.length - 1];
    const addNode = (node) => { attach(top(), [node]); if (isElement(node)) stack.push(node); };
    while (at < html.length) {
      const lt = html.indexOf("<", at);
      if (lt < 0) {
        const wordsNode = make("", Text); of(wordsNode).data = decodeEntities(html.slice(at)); attach(top(), [wordsNode]); break;
      }
      if (lt > at) { const wordsNode = make("", Text); of(wordsNode).data = decodeEntities(html.slice(at, lt)); attach(top(), [wordsNode]); }
      if (html.startsWith("<!--", lt)) throw refuse(`comments in innerHTML are not in ${VERSION}`);
      const rest = html.slice(lt);
      if (rest.startsWith("</")) {
        const m = /^<\/\s*([a-zA-Z][\w-]*)\s*>/.exec(rest);
        if (!m) throw refuse(`malformed closing tag in innerHTML is not in ${VERSION}`);
        const name = m[1].toLowerCase();
        if (stack.length === 1) throw refuse(`closing tag ${name} has no open element in ${VERSION}`);
        const expected = of(top()).tag;
        if (expected !== name) throw refuse(`closing tag ${name} does not match ${expected} in ${VERSION}`);
        stack.pop(); at = lt + m[0].length; continue;
      }
      if (rest.startsWith("<!")) throw refuse(`declarations in innerHTML are not in ${VERSION}`);
      const open = /^<([a-zA-Z][\w-]*)((?:\s+[^\s=/>]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'>]+))?)*)\s*(\/?)>/.exec(rest);
      if (!open) throw refuse(`malformed markup in innerHTML is not in ${VERSION}`);
      const tag = open[1].toLowerCase();
      if (["script", "style", "template", "svg", "iframe", "object", "embed"].includes(tag)) throw refuse(`<${tag}> in innerHTML is not in ${VERSION}`);
      const node = make(tag), self = of(node);
      const attrs = open[2] || "", re = /([^\s=/>]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+)))?/g;
      let am;
      while ((am = re.exec(attrs))) {
        const name = am[1], value = decodeEntities(am[2] ?? am[3] ?? am[4] ?? "");
        if (/^placeholder$/i.test(name) && name !== name.toLowerCase()) throw refuse(`placeholder attribute ${name} is not in ${VERSION}`);
        if (tag === "option" && /^(?:value|selected|disabled)$/i.test(name) && name !== name.toLowerCase()) throw refuse(`option attribute ${name} is not in ${VERSION}`);
        if (/^on/i.test(name) || name === "style") throw refuse(`${name} attribute in innerHTML is not in ${VERSION}`);
        if (name === "class") self.classes = [...new Set(value.split(/\s+/).filter(Boolean))];
        else if (name === "id") self.id = value;
        else if (name === "hidden") self.hidden = true;
        else if (/^data-/i.test(name)) self.dataset[dataName(name)] = value;
        else if (name === "disabled" && tag === "option") self.attributes.set(name, value);
        else if (/^disabled$/i.test(name) && tag === "optgroup") throw refuse(`${name} of an option group is not in ${VERSION}`);
        else if (name === "disabled" && CAN_BE_DISABLED.includes(tag)) { self.disabled = true; self.attributes.set(name, ""); }
        else if (name === "selected" && tag === "option") { self.preselected = true; self.attributes.set(name, value); }
        else if (name === "type" || name === "value" && tag === "input") {
          self.attributes.set(name, value);
          if (name === "type") self.type = value;
        }
        else if (["title", "alt", "dateTime", "href", "target", "rel", "value"].includes(name) && !(tag === "option" && name === "value")) self[name] = value;
        else self.attributes.set(name, value);
      }
      if (checkable(self)) {
        if (self.attributes.has("form")) throw refuse(`a checkable control of a form elsewhere is not in ${VERSION}`);
        self.checked = self.attributes.has("checked");
      }
      if (tag === "textarea" && /^\r?\n/.test(html.slice(lt + open[0].length))) throw refuse(`a text area that starts with a new line is not in ${VERSION}`);
      attach(top(), [node]);
      const voidTags = ["area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"];
      if (!open[3] && !voidTags.includes(tag)) stack.push(node);
      at = lt + open[0].length;
    }
    if (stack.length !== 1) throw refuse(`unclosed <${of(top()).tag}> in innerHTML is not in ${VERSION}`);
  };

  const path = (node) => { const up = []; for (let at = node; at; at = of(at).parent) up.unshift(at); return up; };
  // host.root() is a separate artificial tree, but a native attached root
  // sits beneath document.body, which can observe its focusout. Include
  // that body without pretending to model document-wide event propagation.
  const observesUncertainFocus = (node) => uncertainFocus && (of(node) === of(host.document.body) || path(uncertainFocus).some((one) => of(one) === of(node)));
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
    hidden: {
      get() { return of(this).hidden; },
      set(value) {
        if (value && !of(this).hidden && uncertainFocus && path(uncertainFocus).some((one) => of(one) === of(this))) throw refuse(`hiding an element whose focus is uncertain is not in ${VERSION}`);
        change(); of(this).hidden = Boolean(value);
      },
    },
    // A restricted subset of HTML fragments is parsed: elements, attributes
    // (not event handlers or style), text and the common entities.
    innerHTML: {get() { throw refuse(`reading innerHTML is not in ${VERSION}`); }, set(value) { change(); parseHTML(this, value); }},
    open: {
      get() { if (of(this).tag !== "dialog") throw refuse(`open is a dialog's in ${VERSION}`); return Boolean(of(this).open); },
      set(value) { if (of(this).tag !== "dialog") throw refuse(`open is a dialog's in ${VERSION}`); change(); of(this).open = Boolean(value); },
    },
    // Written only: new elements take this one's place, and it is in no place from then on.
    outerHTML: {get() { throw refuse(`reading outerHTML is not in ${VERSION}`); }, set(value) {
      const {parent} = of(this), made = make("template");
      if (!parent || !isElement(parent)) throw refuse(`outerHTML of an element that is in no other is not in ${VERSION}`);
      change();
      parseHTML(made, value);
      const nodes = [...of(made).children];
      for (const node of nodes) detach(node, true);
      this.replaceWith(...nodes);
    }},
    onclick: {get() { return of(this).onclick ?? null; }, set(value) { of(this).onclick = value; }},
    oninput: {get() { return of(this).oninput ?? null; }, set(value) { of(this).oninput = value; }},
    onchange: {get() { return of(this).onchange ?? null; }, set(value) { of(this).onchange = value; }},
    onsubmit: {
      get() { if (of(this).tag !== "form") throw refuse(`onsubmit is a form's in ${VERSION}`); return of(this).onsubmit ?? null; },
      set(value) { if (of(this).tag !== "form") throw refuse(`onsubmit is a form's in ${VERSION}`); of(this).onsubmit = value; },
    },
    readOnly: {
      get() { if (!["input", "textarea"].includes(of(this).tag)) throw refuse(`readOnly is a text field's in ${VERSION}`); return of(this).attributes.has("readonly"); },
      set(value) {
        if (!["input", "textarea"].includes(of(this).tag)) throw refuse(`readOnly is a text field's in ${VERSION}`);
        change();
        if (value) of(this).attributes.set("readonly", ""); else of(this).attributes.delete("readonly");
      },
    },
    onclose: {
      get() { if (of(this).tag !== "dialog") throw refuse(`onclose is a dialog's in ${VERSION}`); return of(this).onclose ?? null; },
      set(value) { if (of(this).tag !== "dialog") throw refuse(`onclose is a dialog's in ${VERSION}`); of(this).onclose = value; },
    },
    children: read(elements), childElementCount: read((node) => elements(node).length),
    firstElementChild: read((node) => elements(node)[0] ?? null), lastElementChild: read((node) => elements(node).at(-1) ?? null),
    nextElementSibling: read((node) => beside(node, 1, isElement)), previousElementSibling: read((node) => beside(node, -1, isElement)),
  });
  for (const name of ["id", "title", "alt", "dateTime", "href", "target", "rel"]) define(Element, {[name]: {get() { return of(this)[name] ?? ""; }, set(value) { change(); of(this)[name] = String(value); }}});
  const setGrouping = (node, name, value) => {
    const self = of(node);
    if (activations.size && checkable(self)) throw refuse(`changing checkable grouping during activation is not in ${VERSION}`);
    if (name === "type" && self.tag === "input") {
      const next = normalizedInputType(value);
      if (self.parent && (checkable(self) || CHECKABLE.includes(next))) throw refuse(`changing the type of a checkable attached input is not in ${VERSION}`);
      if ((checkable(self) || CHECKABLE.includes(next)) && self.value !== undefined) throw refuse(`changing an input value mode is not in ${VERSION}`);
      if (CHECKABLE.includes(next) && self.attributes.has("form")) throw refuse(`a checkable control of a form elsewhere is not in ${VERSION}`);
      self.type = value ?? undefined;
      if (checkable(self) && !self.dirtyChecked) self.checked = self.attributes.has("checked");
    } else if (name === "type") self.type = value ?? undefined;
    if (name === "name" && checkable(self) && self.parent) throw refuse(`changing an attached checkable's name is not in ${VERSION}`);
    if (value === null) self.attributes.delete(name); else self.attributes.set(name, value);
  };
  define(Element, {
    type: {get() { const self = of(this); return self.tag === "input" ? inputType(self) : self.type ?? ""; }, set(value) { change(); setGrouping(this, "type", String(value)); }},
    name: {get() { if (![...FIELDS, "button"].includes(of(this).tag)) throw refuse(`name of another element is not in ${VERSION}`); return of(this).attributes.get("name") ?? ""; }, set(value) { if (![...FIELDS, "button"].includes(of(this).tag)) throw refuse(`name of another element is not in ${VERSION}`); change(); setGrouping(this, "name", String(value)); }},
    checked: {
      get() { if (!checkable(of(this))) throw refuse(`checked state of another element is not in ${VERSION}`); owner(this); return Boolean(of(this).checked); },
      set(value) { if (activations.size) throw refuse(`writing checked state during activation is not in ${VERSION}`); change(); owner(this); setChecked(this, Boolean(value)); of(this).dirtyChecked = true; },
    },
    noValidate: {
      get() { if (of(this).tag !== "form") throw refuse(`noValidate is a form's in ${VERSION}`); return of(this).attributes.has("novalidate"); },
      set(value) { if (of(this).tag !== "form") throw refuse(`noValidate is a form's in ${VERSION}`); change(); if (value) of(this).attributes.set("novalidate", ""); else of(this).attributes.delete("novalidate"); },
    },
  });
  // Only visible native buttons with qualified surrounding state participate
  // in the focused-disable contract. CSS/layout/paint are not observed;
  // known inline style changes or unmodelled owner/visibility are refused.
  const focusableNativeButton = (node) => {
    const self = of(node);
    return self.tag === "button" && !self.attributes.has("form") && (!owner(node) || self.type === "button") &&
      !path(node).some((one) => {
        const state = of(one);
        return state.hidden || state.styled || state.tag === "dialog" && !state.open ||
          state.attributes.has("popover") && !state.popped || state.tag === "fieldset" && state.attributes.has("disabled");
      });
  };
  const focusObservers = (nodes) => {
    const kinds = ["blur","focusout","focus","focusin"];
    return [...nodes, host.document.body].some((one) => {
      const state = of(one);
      return state.listeners.some(({kind}) => kinds.includes(kind)) || kinds.some((kind) => Object.hasOwn(state.raw, "on" + kind));
    });
  };
  // A disabled button gets no click. An option reflects its own content
  // attribute, independently of selectedness and any ancestor.
  define(Element, {disabled: {
    get() { if (of(this).tag === "option") return of(this).attributes.has("disabled"); if (!CAN_BE_DISABLED.includes(of(this).tag)) throw refuse(`disabled is a control's in ${VERSION}`); return of(this).disabled ?? false; },
    set(value) {
      if (of(this).tag === "option") { change(); writeOptionDisabled(this, value ? "" : null); return; }
      if (!CAN_BE_DISABLED.includes(of(this).tag)) throw refuse(`disabled is a control's in ${VERSION}`);
      if (value && focused && of(focused) === of(this)) {
        // Both observed engines retain focus through the setter, but a
        // later blur can occur at a browser-dependent time. No source
        // observation of that uncertain focus or its events is qualified.
        if (!focusableNativeButton(this) || focusObservers(path(this))) throw refuse(`disabling this focused control with these observations is not in ${VERSION}`);
        uncertainFocus = this;
      }
      change();
      of(this).disabled = Boolean(value);
      if (value) of(this).attributes.set("disabled", ""); else of(this).attributes.delete("disabled");
    },
  }});
  // optionValue reads a select's option the way a browser does: its value
  // attribute when present, otherwise its text, which has no outer or double spaces.
  const optionText = (option) => text(option).replace(/[\t\n\f\r ]+/g, " ").replace(/^ | $/g, "");
  const optionValue = (option) => of(option).attributes.get("value") ?? optionText(option);
  // options is what a select offers now, always the same object. It is no array, and
  // has only what is given here.
  const options = (select) => of(select).options ??= new Proxy({}, {
    get(_, name) {
      const now = offered(select);
      if (name === Symbol.iterator) return () => now[Symbol.iterator]();
      if (name === "length" || (typeof name === "string" && /^\d+$/.test(name))) return now[name];
      throw refuse(`options.${String(name)} is not in ${VERSION}`);
    },
    set(_, name) { throw refuse(`options.${String(name)} cannot be set in ${VERSION}`); },
  });
  define(Element, {
    tabIndex: {get() { return of(this).tabIndex ?? (CONTROLS.includes(of(this).tag) ? 0 : -1); }, set(value) { change(); of(this).tabIndex = Number(value); }},
    value: {
      get() {
        if (of(this).tag === "option") return optionValue(this);
        if (!FIELDS.includes(of(this).tag)) throw refuse(`value is a field's in ${VERSION}`);
        if (of(this).tag === "select") return of(this).chosen ? optionValue(of(this).chosen) : "";
        // Until it is given a value, a text area has its own text.
        if (checkable(of(this))) return of(this).attributes.get("value") ?? "on";
        if (inputType(of(this)) === "file") return "";
        return of(this).value ?? (of(this).tag === "textarea" ? text(this) : of(this).attributes.get("value") ?? "");
      },
      set(value) {
        if (of(this).tag === "option") {
          // HTMLOptionElement.value reflects the content attribute. Its
          // selectedness is independent: editing a selected option's value
          // changes the value reported by the select, not which option wins.
          if (typeof value !== "string" && !(typeof value === "number" && Number.isFinite(value))) throw refuse(`that option value is not in ${VERSION}`);
          change(); of(this).attributes.set("value", String(value)); return;
        }
        if (!FIELDS.includes(of(this).tag) || /\r/.test(value)) throw refuse(`that value is not in ${VERSION}`);
        change();
        if (of(this).tag === "select") {
          of(this).chosen = offered(this).find((option) => optionValue(option) === String(value)) ?? null;
          return;
        }
        if (inputType(of(this)) === "file" && String(value) !== "") throw refuse(`setting a file input to a nonempty value is not in ${VERSION}`);
        if (checkable(of(this))) of(this).attributes.set("value", String(value));
        else of(this).value = String(value);
      },
    },
  });
  define(Element, {
    options: {get() { if (of(this).tag !== "select") throw refuse(`options is a select's in ${VERSION}`); return options(this); }},
    text: {get() { if (of(this).tag !== "option") throw refuse(`text is an option's in ${VERSION}`); return optionText(this); }},
  });
  // Written, never read back: a browser may give these in another form.
  for (const name of ["src", "decoding", "width", "height", "autocomplete", "htmlFor", "onerror"]) define(Element, {[name]: {get() { throw refuse(`reading ${name} is not in ${VERSION}`); }, set() { change(); }}});
  define(Element, {required: {
    get() { if (!FIELDS.includes(of(this).tag)) throw refuse(`required is a field's in ${VERSION}`); return of(this).attributes.has("required"); },
    set(value) { if (!FIELDS.includes(of(this).tag)) throw refuse(`required is a field's in ${VERSION}`); change(); if (value) of(this).attributes.set("required", ""); else of(this).attributes.delete("required"); },
  }});
  // The native input and textarea DOMString property reflects its own
  // content attribute. Rendering placeholder glyphs is not a DOM promise.
  define(Element, {placeholder: {
    get() { if (!["input", "textarea"].includes(of(this).tag)) throw refuse(`placeholder is a text field's in ${VERSION}`); return of(this).attributes.get("placeholder") ?? ""; },
    set(value) { if (!["input", "textarea"].includes(of(this).tag) || typeof value !== "string") throw refuse(`that placeholder is not in ${VERSION}`); change(); of(this).attributes.set("placeholder", value); },
  }});
  const plain = (name, node) => { if (/^disabled$/i.test(name) && of(node).tag === "optgroup") throw refuse(`disabled of an option group is not in ${VERSION}`); if (name === "disabled" && of(node).tag === "option") return name; if (/^(data-|class$|id$|hidden$|disabled$)/.test(name)) throw refuse(`attribute ${name} is set through its property in ${VERSION}`); return name; };
  const checkedOptionAttribute = (node, name) => {
    if (/^placeholder$/i.test(name) && name !== name.toLowerCase()) throw refuse(`placeholder attribute ${name} is not in ${VERSION}`);
    if (of(node).tag === "option" && /^(?:value|selected|disabled)$/i.test(name) && name !== name.toLowerCase()) throw refuse(`option attribute ${name} is not in ${VERSION}`);
    return name;
  };
  const writeOptionDisabled = (node, value) => {
    const select = path(node).findLast((one) => of(one).tag === "select");
    // The engines retain an existing choice even when it becomes disabled.
    // With no choice and all options disabled, Chromium and WebKit select a
    // newly enabled option; Firefox did not. Refuse before changing state.
    // Do not guess an explicitly deselected select that is already selectable.
    if (select) {
      const state = of(select);
      if (complexSelectMode(state)) throw refuse(`disabled options of this select are not in ${VERSION}`);
      if (!state.chosen) {
        const now = offered(select);
        if (!now.includes(node) || now.some((one) => !of(one).attributes.has("disabled"))) throw refuse(`changing disabledness of an otherwise selectable select with no choice is not in ${VERSION}`);
        if (value === null) throw refuse(`automatic selection when an all-disabled select is re-enabled is not portable in ${VERSION}`);
      }
    }
    if (value === null) of(node).attributes.delete("disabled"); else of(node).attributes.set("disabled", value);
  };
  const writeAttribute = (node, name, value) => {
    const self = of(node);
    checkedOptionAttribute(node, name);
    if (self.tag === "option" && name === "disabled") { writeOptionDisabled(node, value); return; }
    if (self.tag === "select" && value !== null && /^(?:multiple|size)$/i.test(name) && offered(node).some((one) => of(one).attributes.has("disabled"))) throw refuse(`disabled options of this select are not in ${VERSION}`);
    if (name === "type" || name === "name") { setGrouping(node, name, value); return; }
    if (self.tag === "option" && name === "selected") throw refuse(`changing an option's selected attribute is not in ${VERSION}`);
    if (name === "form" && (checkable(self) || FIELDS.includes(self.tag) || self.tag === "button")) throw refuse(`a control of a form elsewhere is not in ${VERSION}`);
    if (value === null) self.attributes.delete(name); else self.attributes.set(name, value);
    if (name === "checked" && checkable(self)) {
      if (activations.size) throw refuse(`writing checked attribute during activation is not in ${VERSION}`);
      if (!self.dirtyChecked) setChecked(node, value !== null);
    }
  };
  Object.assign(Element.prototype, {
    prepend(...nodes) { change(); if (nodes.includes(of(this).children[0])) throw refuse("prepend covers nodes that are not first already"); attach(this, nodes, of(this).children[0] ?? null); },
    // A deep copy is in no place, hears nothing, and shares nothing with what it was
    // made from. Fields, dialogs and written styles have a state of their own: not here.
    cloneNode(deep) {
      if (deep !== true) throw refuse(`a copy without what is inside is not in ${VERSION}`);
      const copy = (node) => {
        const from = of(node);
        if (from.kind === Text) return words(from.data);
        if (from.kind !== Element || [...FIELDS, "option", "optgroup", "dialog", "form"].includes(from.tag) || from.popped || from.styled) throw refuse(`a copy of ${from.tag || "that node"} is not in ${VERSION}`);
        const made = make(from.tag), self = of(made);
        for (const name of ["id", "type", "title", "alt", "dateTime", "href", "target", "rel", "tabIndex", "disabled"]) if (from[name] !== undefined) self[name] = from[name];
        self.hidden = from.hidden;
        self.classes = [...from.classes];
        self.attributes = new Map(from.attributes);
        Object.assign(self.dataset, from.dataset);
        attach(made, from.children.map(copy));
        return made;
      };
      return copy(this);
    },
    insertAdjacentHTML(where, html) {
      if (!["beforeend", "beforebegin", "afterend"].includes(where)) throw refuse(`insertAdjacentHTML ${where} is not in ${VERSION}`);
      const {parent} = of(this);
      if (where === "beforebegin" && !(parent && isElement(parent))) throw refuse(`insertAdjacentHTML before an element that is in no other is not in ${VERSION}`);
      if (where === "afterend" && !(parent && isElement(parent))) throw refuse(`insertAdjacentHTML ${where} of an element that is in no other is not in ${VERSION}`);
      change();
      const made = make("template");
      parseHTML(made, html);
      if (where === "beforeend") attach(this, [...of(made).children]);
      else if (where === "beforebegin") attach(parent, [...of(made).children], this);
      else attach(parent, [...of(made).children], beside(this, 1));
    },
    replaceChildren(...nodes) { change(); attach(this, nodes, null, true); },
    setAttribute(name, value) {
      if (/^data-/i.test(name)) { of(this).dataset[dataName(name)] = value; return; }
      change(); writeAttribute(this, plain(name, this), String(value));
    },
    removeAttribute(name) {
      if (/^data-/i.test(name)) { delete of(this).dataset[dataName(name)]; return; }
      change(); writeAttribute(this, plain(name, this), null);
    },
    hasAttribute(name) { return this.getAttribute(name) !== null; },
    // A disabled, hidden or detached element, and one that is no control and has
    // no tabIndex, does not take the focus, and nothing happens.
    focus() {
      const self = of(this), able = CONTROLS.includes(self.tag) ? !self.disabled : self.tabIndex !== undefined;
      if (!able || !this.isConnected || path(this).some((node) => of(node).hidden)) return;
      if (uncertainFocus) {
        // A qualified explicit native button focus establishes the final
        // focus in either observed engine, whether or not the prior blur
        // already happened. We cannot promise that prior event timing.
        if (!focusableNativeButton(uncertainFocus) || !focusableNativeButton(this) || focusObservers([...path(uncertainFocus), ...path(this)])) throw refuse(`focus movement from uncertain focus with these observations is not in ${VERSION}`);
        focused = this;
        uncertainFocus = null;
        return;
      }
      if (focused && of(focused) === self) return;
      const was = focused;
      focused = this;
      if (was) host.dispatch(was, "blur");
      if (focused === this) host.dispatch(this, "focus");
    },
    select() { if (!FIELDS.includes(of(this).tag)) throw refuse(`select is a field's in ${VERSION}`); },
    getAttribute(name) {
      if (/^data-/i.test(name)) return of(this).dataset[dataName(name)] ?? null;
      return of(this).attributes.get(checkedOptionAttribute(this, plain(name, this))) ?? null;
    },
    matches(wanted) { return matcher(wanted)(this, this); },
    closest(wanted) { const fits = matcher(wanted); for (const node of path(this).reverse()) if (isElement(node) && fits(node, this)) return node; return null; },
    click() { host.dispatch(this, "click"); },
    showModal() {
      if (of(this).tag !== "dialog") throw refuse(`showModal is a dialog's in ${VERSION}`);
      if (!this.isConnected) throw refuse(`showModal on a detached dialog is not in ${VERSION}`);
      change();
      of(this).open = true;
    },
    close() {
      if (of(this).tag !== "dialog") throw refuse(`close is a dialog's in ${VERSION}`);
      if (!of(this).open) { of(this).open = false; return; }
      const {onclose, listeners} = of(this), heard = listeners.some(({kind}) => kind === "close");
      if (onclose && heard) throw refuse(`which of onclose and a close listener is first is not in ${VERSION}`);
      if (!closes && (onclose || heard)) throw refuse(`when a dialog tells that it closed is not in ${VERSION}`);
      change();
      of(this).open = false;
      closes?.(() => host.dispatch(this, "close", {currentTarget: this}));
    },
    addEventListener(kind, listener, options) {
      if (uncertainFocus && ["blur","focusout","focus","focusin"].includes(kind) && observesUncertainFocus(this)) throw refuse(`observing uncertain focus through ${kind} is not in ${VERSION}`);
      of(this).listeners.push({kind, listener, options});
    },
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
    get activeElement() {
      if (uncertainFocus) throw refuse(`activeElement while focus after disabling is uncertain is not in ${VERSION}`);
      return focused ?? host.document.body;
    },
    // What host.root() gave, in that order, is what the document holds.
    getElementById: (id) => { for (const root of roots) for (const node of below(root)) if (id && of(node).id === String(id)) return node; return null; },
    querySelector: (wanted) => { for (const root of roots) { const found = root.querySelector(wanted); if (found) return found; } return null; },
    querySelectorAll: (wanted) => roots.flatMap((root) => root.querySelectorAll(wanted)),
  });
  host.root = () => { const root = make("div"); of(root).root = true; roots.push(root); return root; };
  host.children = elements;
  // A button that names a popover shows or hides it after its click was heard, unless a
  // listener prevented that. Escape and a click elsewhere, which also close one, are
  // not here, and neither are its toggle events or a second popover.
  const pop = (button) => {
    const name = of(button).tag === "button" && of(button).attributes.get("popovertarget"), target = name && host.document.getElementById(name);
    if (!target || !of(target).attributes.has("popover") || !button.isConnected) return;
    if (!["", "auto"].includes(of(target).attributes.get("popover"))) throw refuse(`a popover that is not auto is not in ${VERSION}`);
    const self = of(target), action = of(button).attributes.get("popovertargetaction"), open = action === "show" || (action !== "hide" && !self.popped);
    if (open === Boolean(self.popped)) return;
    if (self.listeners.some(({kind}) => /toggle$/.test(kind))) throw refuse(`toggle events of a popover are not in ${VERSION}`);
    if (open && popped) throw refuse(`a second open popover is not in ${VERSION}`);
    change();
    self.popped = open;
    popped = open ? target : null;
  };
  // A submit button of a form that is in the document tells the form, after its click was
  // heard. What a browser would do next, or do instead if a field is not valid, is not here.
  const submit = (button) => {
    if (of(button).tag !== "button" || !["", "submit"].includes(of(button).type ?? "") || !button.isConnected) return;
    if (of(button).attributes.has("form")) throw refuse(`a button of a form elsewhere is not in ${VERSION}`);
    const form = path(button).findLast((node) => of(node).tag === "form");
    if (!form) return;
    if (of(button).attributes.has("formnovalidate")) throw refuse(`submitter formnovalidate is not in ${VERSION}`);
    if (of(button).attributes.has("popovertarget")) throw refuse(`a submit button with a popover is not in ${VERSION}`);
    for (const field of below(form)) {
      const {attributes} = of(field);
      if (FIELDS.includes(of(field).tag)) { owner(field); enabled(field); }
      if (of(form).attributes.has("novalidate")) continue;
      const type = inputType(of(field));
      if (["url", "email"].includes(type) && field.value !== "") throw refuse(`checking the URL or email of a form is not in ${VERSION}`);
      // An optional empty datetime-local with no date-specific constraint
      // is valid, even under a hidden ancestor. Do not model nonempty local
      // date parsing, normalisation, min/max or steps as though they are valid.
      if (type === "datetime-local" && (field.value !== "" || ["min","max","step"].some((name) => attributes.has(name)))) throw refuse(`checking this datetime-local field is not in ${VERSION}`);
      // The file picker hint accept and flag multiple do not constrain form
      // submission of an optional empty picker. Native selection is not in
      // this model; an externally supplied FileList could not attest it.
      if (type === "file" && (field.value !== "" || Object.hasOwn(of(field).raw, "files"))) throw refuse(`checking a file selection is not in ${VERSION}`);
      if (["date", "month", "week", "time", "range", "color"].includes(type) || attributes.has("multiple") && type !== "file") throw refuse(`checking this form field type is not in ${VERSION}`);
      if (type === "number") {
        // Only the already-covered integral default-step number fields. A
        // decimal step/base, bad text or unsupported constraint must refuse.
        const integer = (value) => /^-?\d+$/.test(value) && Number.isSafeInteger(Number(value));
        if (field.value !== "" && !integer(field.value) || attributes.has("min") && !integer(attributes.get("min")) || attributes.has("value") && attributes.get("value") !== "" && !integer(attributes.get("value"))) throw refuse(`checking this number field is not in ${VERSION}`);
      }
      if (["required", "pattern", "minlength", "maxlength", "max", "step"].some((name) => attributes.has(name)) || (attributes.has("min") && !(Number(field.value) >= Number(attributes.get("min"))))) throw refuse(`checking the fields of a form is not in ${VERSION}`);
    }
    let prevented = false;
    hear(form, "submit", {currentTarget: form, preventDefault() { prevented = true; }});
    if (!prevented) throw refuse(`a form that is really sent is not in ${VERSION}`);
  };
  // A direct edit or activation's ordinary bubbling events. The event's target
  // is the original control; the current target is each listener's own node.
  // Capturing/options, arbitrary event injection and shadow DOM are not covered.
  const bubble = (element, kind) => {
    let prevented = false, stopped = false, currentTarget = null;
    const heard = [], route = path(element).reverse();
    const members = Object.assign(Object.create(null), {
      type: kind, target: element, bubbles: true, cancelable: kind === "click",
      preventDefault() { if (kind === "click") prevented = true; },
      stopPropagation() { stopped = true; },
    });
    Object.defineProperties(members, {
      currentTarget: {get: () => currentTarget},
      defaultPrevented: {get: () => prevented},
    });
    const event = new Proxy(members, {
      get(object, name) {
        if (!Object.hasOwn(object, name)) throw refuse(`event ${String(name)} is not in ${VERSION}`);
        return object[name];
      },
      set(_, name) { throw refuse(`writing event ${String(name)} is not in ${VERSION}`); },
      defineProperty(_, name) { throw refuse(`defining event ${String(name)} is not in ${VERSION}`); },
      deleteProperty(_, name) { throw refuse(`deleting event ${String(name)} is not in ${VERSION}`); },
      has(object, name) {
        if (!Object.hasOwn(object, name)) throw refuse(`event ${String(name)} is not in ${VERSION}`);
        return true;
      },
    });
    for (const current of route) {
      currentTarget = current;
      const self = of(current);
      const registered = self.listeners.filter((entry) => entry.kind === kind);
      if (registered.some((entry) => entry.options !== undefined) || (self[`on${kind}`] && registered.length)) throw refuse(`listener options or ordering on a bubbling event is not in ${VERSION}`);
      const listeners = [...(self[`on${kind}`] ? [self[`on${kind}`]] : []), ...registered.map((entry) => entry.listener)];
      for (const listener of listeners) {
        const result = listener.call(current, event);
        heard.push(result);
        if (listener === self[`on${kind}`] && result === false) event.preventDefault();
      }
      if (stopped) break;
    }
    currentTarget = null;
    return {prevented, heard};
  };
  const activate = (element) => {
    if (!enabled(element)) return [];
    if (activations.size) throw refuse(`nested checkable activation is not in ${VERSION}`);
    const self = of(element), radio = inputType(self) === "radio";
    const group = radio ? radioGroup(element) : [element];
    const before = group.map((one) => Boolean(of(one).checked)), old = Boolean(self.checked);
    const originalPath = path(element), originalOwner = owner(element), originalType = inputType(self);
    activations.add(element);
    try {
      change(); setChecked(element, radio ? true : !old); self.dirtyChecked = true;
      const {prevented, heard} = bubble(element, "click");
      const now = radio ? radioGroup(element) : [element];
      if (owner(element) !== originalOwner || inputType(self) !== originalType || path(element).length !== originalPath.length || path(element).some((one, i) => one !== originalPath[i]) || now.length !== group.length || now.some((one, i) => one !== group[i])) throw refuse(`changing a checkable's group or tree during activation is not in ${VERSION}`);
      // Mutations of this same checked state by click listeners are outside
      // this activation contract rather than silently assuming default input.
      if (self.checked !== (radio ? true : !old) || group.some((one) => one !== element && of(one).checked)) throw refuse(`changing checked state during activation is not in ${VERSION}`);
      if (prevented) { group.forEach((one, i) => { of(one).checked = before[i]; }); return heard; }
      if (element.isConnected && old !== self.checked) {
        bubble(element, "input"); bubble(element, "change");
      }
      return heard;
    } finally { activations.delete(element); }
  };
  // Proof driver: a text/select edit, not a keyboard/layout/focus simulation.
  // Browser conformance uses native fill/selectOption to attest delegated input.
  host.edit = (element, value) => {
    const self = of(element);
    owner(element);
    if (typeof value !== "string" || self.tag === "input" && /[\r\n]/.test(value) || inputType(self) === "url" && value !== value.trim() || self.attributes.has("multiple")) throw refuse(`that edited value is not in ${VERSION}`);
    const hidden = (node) => path(node).some((one) => {
      const self = of(one);
      return self.hidden || self.tag === "dialog" && !self.open || self.attributes.has("popover") && !self.popped;
    });
    if (!element.isConnected || hidden(element) || !enabled(element) || self.attributes.has("readonly") || !(self.tag === "select" || self.tag === "textarea" || ["text", "url"].includes(inputType(self)))) throw refuse(`editing this control is not in ${VERSION}`);
    if (self.tag === "select") {
      const option = offered(element).find((one) => optionValue(one) === String(value));
      if (!option || hidden(option) || of(option).attributes.has("disabled")) throw refuse(`editing to an unavailable option is not in ${VERSION}`);
    }
    element.value = value;
    bubble(element, "input");
    if (self.tag === "select") bubble(element, "change");
  };
  host.dispatch = (element, kind, more = {}) => {
    if (["keydown","keypress","keyup"].includes(kind) && uncertainFocus && of(uncertainFocus) === of(element)) throw refuse(`keyboard behaviour of a button whose focus is uncertain is not in ${VERSION}`);
    if (kind === "click" && !["input", "button", "select", "textarea", "a"].includes(of(element).tag) && path(element).some((one) => of(one).tag === "label")) throw refuse(`label activation is not in ${VERSION}`);
    if (kind === "click" && checkable(of(element))) {
      if (Object.keys(more).length) throw refuse(`checkable activation with extra event fields is not in ${VERSION}`);
      return activate(element);
    }
    if (["input", "change"].includes(kind) && FIELDS.includes(of(element).tag)) {
      if (Object.keys(more).length) throw refuse(`field event with extra fields is not in ${VERSION}`);
      return bubble(element, kind).heard;
    }
    if (kind === "click" && of(element).tag === "option" && of(element).attributes.has("disabled")) throw refuse(`clicking a disabled option is not in ${VERSION}`);
    if (kind === "click" && CAN_BE_DISABLED.includes(of(element).tag) && !enabled(element)) return [];
    let prevented = false;
    const heard = hear(element, kind, {preventDefault() { prevented = true; }, ...more});
    if (kind === "click" && !of(element).disabled && !prevented) { pop(element); submit(element); }
    return heard;
  };
  const hear = (element, kind, more) => (kind === "click" && of(element).disabled ? [] : [
    ...(["click", "close", "submit"].includes(kind) && of(element)[`on${kind}`] ? [of(element)[`on${kind}`]] : []),
    ...of(element).listeners.filter((entry) => entry.kind === kind).map((entry) => entry.listener),
  ]).map((listener) => listener({type: kind, target: element, stopPropagation() {}, ...more}));
  // new Option(label, value) is an option that nothing holds yet.
  host.Option = class Option {
    constructor(...given) {
      if (given.length !== 2 || given.some((one) => typeof one !== "string")) throw refuse(`an Option of anything but a label and a value is not in ${VERSION}`);
      const option = make("option");
      if (given[0]) attach(option, [words(given[0])]);
      of(option).attributes.set("value", given[1]);
      return option;
    }
  };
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
