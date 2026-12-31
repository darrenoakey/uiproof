// The promises of primitives.mjs as cases. Each case runs against the contract
// here and, in UIProof's own browser lane, against a real document. An
// application that uses UIProof never runs the second half.
//
// A case gets a document, an attached root, AbortController and
// MutationObserver, and returns plain data.
export const cases = {
  "text replaces children"(document, root) {
    const child = document.createElement("div");
    root.append(child);
    root.textContent = "words";
    return [root.textContent, child.isConnected];
  },
  "text is read through children"(document, root) {
    const [a, b] = [document.createElement("span"), document.createElement("span")];
    a.textContent = "one ";
    b.textContent = "two";
    root.append(a, b);
    return root.textContent;
  },
  "append moves an attached element to the end"(document, root) {
    const [a, b] = ["a", "b"].map((name) => { const e = document.createElement("div"); e.className = name; e.textContent = name; return e; });
    root.append(a, b);
    root.append(a);
    return root.textContent;
  },
  "replaceChildren detaches what was there"(document, root) {
    const [a, b] = [document.createElement("div"), document.createElement("div")];
    root.append(a);
    root.replaceChildren(b);
    return [a.isConnected, b.isConnected];
  },
  "remove works on a detached element"(document, root) {
    const a = document.createElement("div");
    a.remove();
    root.append(a);
    a.remove();
    return a.isConnected;
  },
  "an element under a detached one is not connected"(document) {
    const [a, b] = [document.createElement("div"), document.createElement("div")];
    a.append(b);
    return b.isConnected;
  },
  "class names and classList are one state"(document) {
    const a = document.createElement("div");
    a.className = " x  y x ";
    a.classList.add("z");
    a.classList.remove("y");
    return [a.classList.contains("x"), a.classList.contains("y"), a.classList.contains("z"), a.classList.toggle("x"), a.classList.toggle("x", true), a.classList.contains("x")];
  },
  "attributes are strings, and null when absent"(document) {
    const a = document.createElement("div");
    const before = a.getAttribute("aria-busy");
    a.setAttribute("aria-busy", false);
    const set = a.getAttribute("aria-busy");
    a.removeAttribute("aria-busy");
    return [before, set, a.getAttribute("aria-busy")];
  },
  "data values are strings, and missing ones undefined"(document) {
    const a = document.createElement("div");
    a.dataset.testid = 5;
    const set = a.dataset.testid;
    delete a.dataset.testid;
    return [set, a.dataset.other === undefined, a.dataset.testid === undefined];
  },
  "querySelector finds the first match below, by class or test id"(document, root) {
    const [outer, inner, last] = ["outer", "inner", "last"].map((text) => { const e = document.createElement("div"); e.className = "row"; e.dataset.testid = text; return e; });
    outer.append(inner);
    root.append(outer, last);
    return [root.querySelector(".row").dataset.testid, outer.querySelector(".row").dataset.testid, root.querySelector('[data-testid="last"]') === last, inner.querySelector(".row")];
  },
  "hidden is a flag"(document) {
    const a = document.createElement("div");
    const before = a.hidden;
    a.hidden = true;
    return [before, a.hidden];
  },
  "aborting sets the signal at once, and again changes nothing"(document, root, AbortController) {
    const a = new AbortController();
    const before = a.signal.aborted;
    a.abort();
    a.abort();
    return [before, a.signal.aborted];
  },
  "abort listeners run at once and once, unless removed"(document, root, AbortController) {
    const a = new AbortController(), heard = [];
    const removed = () => heard.push("removed");
    a.signal.addEventListener("abort", () => heard.push(`first ${a.signal.aborted}`), {once: true});
    a.signal.addEventListener("abort", removed, {once: true});
    a.signal.removeEventListener("abort", removed);
    a.abort();
    a.abort();
    return heard;
  },
  "strings and text are nodes, and elements are counted apart"(document) {
    const a = document.createElement("div"), b = document.createElement("i");
    a.append("one ", b, document.createTextNode("two"), document.createComment("three"));
    b.textContent = "and ";
    return [a.textContent, a.childNodes.length, a.children.length, a.childElementCount, a.lastChild.nodeType, a.firstChild.data, a.firstElementChild === b];
  },
  "a fragment gives its nodes away"(document) {
    const a = document.createElement("div"), f = document.createDocumentFragment();
    f.append("one", document.createElement("i"));
    a.append(f);
    return [a.childNodes.length, f.childNodes.length];
  },
  "insertBefore moves, and null means the end"(document) {
    const a = document.createElement("div"), [b, c, d] = ["b", "c", "d"].map((name) => { const e = document.createElement("i"); e.textContent = name; return e; });
    a.append(b, c);
    a.insertBefore(d, b);
    a.insertBefore(b, null);
    return [a.textContent, d.nextSibling === c, d.nextElementSibling === c, b.nextSibling, b.parentNode === a];
  },
  "one call is one record of the child list, and a moved node leaves first"(document, root, AbortController, MutationObserver) {
    const [a, b, c] = ["a", "b", "c"].map((name) => { const e = document.createElement("i"); e.textContent = name; return e; });
    const observer = new MutationObserver(() => {}), names = (list) => [...list].map((node) => node.textContent).join("");
    observer.observe(root, {childList: true});
    root.append(a, b);
    root.replaceChildren(b, c);
    c.remove();
    root.textContent = "";
    const seen = observer.takeRecords().map((record) => `+${names(record.addedNodes)}-${names(record.removedNodes)}`);
    observer.disconnect();
    root.append(a);
    return [seen, observer.takeRecords().length];
  },
  "a link keeps a full address"(document) {
    const a = document.createElement("a");
    a.href = "https://example.com/x";
    a.target = "_blank";
    a.rel = "noopener";
    return [a.href, a.target, a.rel];
  },
  "text grows through data"(document) {
    const a = document.createElement("div");
    a.append("one");
    a.lastChild.data += " two";
    return [a.textContent, a.childNodes.length];
  },
  "empty innerHTML clears"(document) {
    const a = document.createElement("div");
    a.append("one", document.createElement("i"));
    a.innerHTML = "";
    return a.childNodes.length;
  },
  "after puts nodes behind an attached one"(document) {
    const a = document.createElement("div"), [b, c] = ["b", "c"].map((name) => { const e = document.createElement("i"); e.textContent = name; return e; });
    a.append(b, c);
    b.after("1", "2");
    c.after("3");
    return a.textContent;
  },
  "selectors: child, descendant, attribute, :not, :scope and lists"(document, root) {
    const [a, b, c] = ["a", "b", "c"].map((name) => { const e = document.createElement(name === "c" ? "button" : "div"); e.className = `x ${name}`; e.id = name; return e; });
    b.dataset.nodeId = "7";
    b.setAttribute("role", "status");
    a.append(b);
    b.append(c);
    root.append(a);
    const ids = (selector, from = root) => [...from.querySelectorAll(selector)].map((e) => e.id).join("");
    return [ids(".a > .x"), ids(".a .x"), ids("#b, button"), ids('[data-node-id="7"]'), ids('[role="status"]'), ids(".x:not(.b)"), ids(":scope > .x"), ids("*", a), c.closest(".a").id, b.matches(".a > .b")];
  },
  "position in the document"(document, root) {
    const [a, b, c] = [0, 0, 0].map(() => document.createElement("div"));
    b.append(c);
    root.append(a, b);
    return [a.compareDocumentPosition(c) & 4, c.compareDocumentPosition(a) & 4, root.contains(c), a.contains(c)];
  },
  "data values are attributes too"(document) {
    const a = document.createElement("div");
    a.dataset.rawText = "x";
    return [a.getAttribute("data-raw-text"), a.getAttribute("data-other")];
  },
  "class names are read back in order, and an added one is last"(document) {
    const a = document.createElement("div");
    a.className = "x y"; // with single spaces and no repeats; a browser keeps others as written
    const before = a.className;
    a.classList.add("z");
    return [before, a.className];
  },
  "the first and last elements pass over text"(document) {
    const a = document.createElement("div"), [b, c] = [document.createElement("i"), document.createElement("i")];
    const before = a.lastElementChild;
    a.append("one", b, c, "two");
    return [before, a.firstElementChild === b, a.lastElementChild === c];
  },
  "lastChild is the last element, or null"(document) {
    const [a, b] = [document.createElement("div"), document.createElement("div")];
    const before = a.lastChild;
    a.append(b);
    return [before, a.lastChild === b];
  },
  "prepend puts nodes first, and moves an attached one"(document) {
    const a = document.createElement("div"), [b, c, d] = ["b", "c", "d"].map((name) => { const e = document.createElement("i"); e.textContent = name; return e; });
    a.prepend(b);
    a.append(c);
    a.prepend(d, "1");
    a.prepend(c);
    return a.textContent;
  },
  "a disabled button gets no click, and keeps its handler"(document, root) {
    const a = document.createElement("button"), heard = [], before = a.disabled;
    a.type = "button";
    root.append(a);
    a.onclick = () => heard.push(a.disabled);
    a.disabled = true;
    a.click();
    a.disabled = false;
    a.click();
    return [before, heard];
  },
  "the focus goes to a control that can take it, and else stays"(document, root) {
    const [a, b, plain, off, away] = ["button", "input", "div", "button", "button"].map((tag, i) => { const e = document.createElement(tag); e.id = `focus-${i}`; return e; });
    const at = () => document.activeElement === document.body ? "body" : document.activeElement.id, seen = [at()];
    off.disabled = true;
    root.append(a, b, plain, off);
    for (const one of [a, plain, off, away, b]) { one.focus({preventScroll: true}); seen.push(at()); }
    plain.tabIndex = 0;
    plain.focus();
    return [...seen, at(), a.tabIndex, document.createElement("div").tabIndex];
  },
  "a hidden element does not take the focus"(document, root) {
    const [box, a] = [document.createElement("div"), document.createElement("button")];
    box.append(a);
    root.append(box);
    box.hidden = true;
    a.focus();
    const hidden = document.activeElement === a;
    box.hidden = false;
    a.focus();
    return [hidden, document.activeElement === a];
  },
  "an element that leaves its place loses the focus"(document, root) {
    const [box, a, b] = ["div", "button", "button"].map((tag) => document.createElement(tag)), seen = [];
    box.append(a);
    root.append(box, b);
    for (const leave of [() => root.append(box), () => box.replaceChildren(), () => { box.append(a); a.focus(); box.remove(); }]) {
      if (box.isConnected && !a.isConnected) box.append(a);
      a.focus();
      const had = document.activeElement === a;
      leave();
      seen.push([had, document.activeElement === document.body]);
    }
    return seen;
  },
  "moving the focus tells the old element first"(document, root) {
    const [a, b] = ["a", "b"].map((id) => { const e = document.createElement("input"); e.id = id; return e; }), heard = [];
    for (const one of [a, b]) for (const kind of ["blur", "focus"]) one.addEventListener(kind, (event) => heard.push(`${event.type} ${one.id}`));
    root.append(a, b);
    a.focus();
    a.focus();
    b.focus();
    return heard;
  },
  "getElementById and querySelector of the document see what is attached"(document, root) {
    const a = document.createElement("div");
    a.id = "here-1";
    const before = [document.getElementById("here-1"), document.querySelector("#here-1")];
    root.append(a);
    return [...before, document.getElementById("here-1") === a, document.querySelector("#here-1") === a];
  },
  "replaceWith puts a node in the same place"(document, root) {
    const [a, b, c] = ["a", "b", "c"].map((text) => { const e = document.createElement("i"); e.textContent = text; return e; });
    root.append(a, b);
    a.replaceWith(c);
    return [root.textContent, a.isConnected, c.nextSibling === b];
  },
  "an input keeps its text, and select leaves it"(document, root) {
    const a = document.createElement("input"), before = a.value;
    a.type = "text";
    a.value = 5;
    root.append(a);
    a.select();
    return [before, a.value, a.hasAttribute("aria-busy"), a.setAttribute("aria-busy", "x"), a.hasAttribute("aria-busy")];
  },
  "an image's words are read back"(document) {
    const a = document.createElement("img"), before = a.alt;
    a.alt = "Image 1";
    a.title = "Click";
    return [before, a.alt, a.title];
  },
  "a text area keeps its text and its lines, and takes the focus"(document, root) {
    const a = document.createElement("textarea"), before = a.value;
    root.append(a);
    a.value = "one\ntwo";
    a.focus();
    return [before, a.value, a.textContent, document.activeElement === a];
  },
  "only elements have classes and match selectors"(document) {
    return [document.createTextNode("x"), document.createComment("x"), document.createElement("i")].map((node) => [typeof node.classList, typeof node.matches]);
  },
};

export const expected = {
  "text replaces children": ["words", false],
  "text is read through children": "one two",
  "append moves an attached element to the end": "ba",
  "replaceChildren detaches what was there": [false, true],
  "remove works on a detached element": false,
  "an element under a detached one is not connected": false,
  "class names and classList are one state": [true, false, true, false, true, true],
  "attributes are strings, and null when absent": [null, "false", null],
  "data values are strings, and missing ones undefined": ["5", true, true],
  "querySelector finds the first match below, by class or test id": ["outer", "inner", true, null],
  "hidden is a flag": [false, true],
  "aborting sets the signal at once, and again changes nothing": [false, true],
  "abort listeners run at once and once, unless removed": ["first true"],
  "strings and text are nodes, and elements are counted apart": ["one and two", 4, 1, 1, 8, "one ", true],
  "a fragment gives its nodes away": [2, 0],
  "insertBefore moves, and null means the end": ["dcb", true, true, null, true],
  "one call is one record of the child list, and a moved node leaves first": [["+ab-", "+-b", "+bc-a", "+-c", "+-b"], 0],
  "a link keeps a full address": ["https://example.com/x", "_blank", "noopener"],
  "text grows through data": ["one two", 1],
  "empty innerHTML clears": 0,
  "after puts nodes behind an attached one": "b12c3",
  "selectors: child, descendant, attribute, :not, :scope and lists": ["b", "bc", "bc", "b", "b", "ac", "a", "bc", "a", true],
  "position in the document": [4, 0, true, false],
  "data values are attributes too": ["x", null],
  "class names are read back in order, and an added one is last": ["x y", "x y z"],
  "the first and last elements pass over text": [null, true, true],
  "lastChild is the last element, or null": [null, true],
  "prepend puts nodes first, and moves an attached one": "cd1b",
  "a disabled button gets no click, and keeps its handler": [false, [false]],
  "the focus goes to a control that can take it, and else stays": ["body", "focus-0", "focus-0", "focus-0", "focus-0", "focus-1", "focus-2", 0, -1],
  "a hidden element does not take the focus": [false, true],
  "an element that leaves its place loses the focus": [[true, true], [true, true], [true, true]],
  "moving the focus tells the old element first": ["focus a", "blur a", "focus b"],
  "getElementById and querySelector of the document see what is attached": [null, null, true, true],
  "replaceWith puts a node in the same place": ["cb", false, true],
  "an input keeps its text, and select leaves it": ["", "5", false, undefined, true],
  "an image's words are read back": ["", "Image 1", "Click"],
  "a text area keeps its text and its lines, and takes the focus": ["", "one\ntwo", "", true],
  "only elements have classes and match selectors": [["undefined", "undefined"], ["undefined", "undefined"], ["object", "function"]],
};
