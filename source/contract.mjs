// The promises of primitives.mjs as cases. Each case runs against the contract
// here and, in UIProof's own browser lane, against a real document. An
// application that uses UIProof never runs the second half.
//
// A case gets a document, an attached root, AbortController, MutationObserver,
// Option, later, which waits until the tasks that are due have run, and edit,
// which performs a native browser fill or selection in the browser lane. It returns
// plain data, or the promise of it. frame waits until the next browser frame.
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
  "innerHTML parses the emitted elements, attributes and text"(document) {
    const a = document.createElement("div");
    a.innerHTML = `<section class="row" data-testid="probe"><button type="button" class="link-button" data-id="conv-1" aria-label="Open &amp; view">Profile &amp; more</button><div class="empty">none</div></section>`;
    const button = a.querySelector("button.profile-turn, button.link-button");
    return [a.childElementCount, button?.matches("button"), button?.textContent, button?.dataset.id, button?.getAttribute("aria-label"), a.querySelector(".row")?.dataset.testid, a.querySelector(".empty")?.textContent];
  },
  "a dialog opens and closes"(document, root) {
    const dialog = document.createElement("dialog");
    root.append(dialog);
    const before = dialog.open;
    dialog.showModal();
    const opened = dialog.open;
    dialog.close();
    const after = dialog.open;
    dialog.close();
    return [before, opened, after, dialog.open];
  },
  "querySelectorAll lists every match below the document in order"(document, root) {
    const a = document.createElement("div"), b = document.createElement("div");
    a.innerHTML = `<button class="profile-turn" data-turn-id="t1">Profile</button><button class="profile-open" data-id="c1">C</button>`;
    b.innerHTML = `<button class="profile-turn" data-turn-id="t2">Profile</button>`;
    root.append(a, b);
    return [...document.querySelectorAll(".profile-turn")].map((e) => e.dataset.turnId).join(",");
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
  "a select keeps its chosen value"(document) {
    const a = document.createElement("select");
    a.innerHTML = `<option value="recent">Most recent</option><option value="tool">Tool</option>`;
    const before = a.value;
    a.value = "tool";
    const chosen = a.value;
    a.value = "recent";
    return [before, chosen, a.value];
  },
  "input and textarea placeholder reflect their own attributes independently of value"(document, root) {
    root.innerHTML = '<input value="typed"><textarea placeholder="initial">note</textarea>';
    const [input, area] = [...root.children];
    const initial = [input.placeholder,input.getAttribute("placeholder"),input.value,area.placeholder,area.getAttribute("placeholder"),area.value];
    input.placeholder = "Filter models by name or provider"; area.placeholder = "Line one\nLine two";
    const set = [input.placeholder,input.getAttribute("placeholder"),input.matches("[placeholder]"),input.value,area.placeholder,area.getAttribute("placeholder"),area.value];
    input.setAttribute("placeholder","literal attribute"); area.removeAttribute("placeholder");
    const attr = [input.placeholder,input.value,area.placeholder,area.hasAttribute("placeholder"),area.value];
    input.placeholder = ""; area.placeholder = "again";
    const empty = [input.placeholder,input.getAttribute("placeholder"),input.hasAttribute("placeholder"),area.placeholder,area.getAttribute("placeholder")];
    input.removeAttribute("placeholder");
    return [initial,set,attr,empty,[input.placeholder,input.getAttribute("placeholder"),input.hasAttribute("placeholder"),input.value]];
  },
  "an option made from a label and a value has both"(document, root, AbortController, MutationObserver, Option) {
    const a = new Option("  Two  words ", "v"), b = new Option("None", ""), c = document.createElement("option");
    c.textContent = " Own  text ";
    return [a.text, a.value, a.getAttribute("value"), a.textContent, a.isConnected, b.text, b.value, b.getAttribute("value"), c.text, c.value, c.getAttribute("value")];
  },
  "option value reflects its attribute without changing selected choice"(document, root) {
    root.innerHTML = '<select><option value="old">Old</option><option selected="selected">  Named  chosen </option></select><datalist><option value="model-a"></option><option> Model  B </option></datalist>';
    const [select,list] = [...root.children], [first,chosen] = [...select.options], [model,fallback] = [...list.querySelectorAll("option")];
    const initial = [first.value, chosen.value, chosen.getAttribute("value"), chosen.getAttribute("selected"), select.value, select.querySelector("option:checked") === chosen, model.value, fallback.value];
    chosen.value = "tier-a"; model.value = 17; fallback.value = "";
    const reflected = [chosen.getAttribute("value"), select.value, select.querySelector("option:checked") === chosen, model.getAttribute("value"), fallback.getAttribute("value"), fallback.value];
    chosen.removeAttribute("value"); model.removeAttribute("value"); fallback.removeAttribute("value");
    const without = [chosen.value, select.value, model.value, fallback.value, chosen.getAttribute("value")];
    chosen.textContent = "  New  name  "; const textChanged = select.value;
    const dynamic = document.createElement("option"); dynamic.value = "new-tier"; dynamic.textContent = "Readable";
    const nextModel = document.createElement("option"); nextModel.value = "new-model";
    select.replaceChildren(dynamic); list.replaceChildren(nextModel);
    const replacement = [dynamic.value, dynamic.getAttribute("value"), select.value, select.querySelector("option:checked") === dynamic, nextModel.value, list.querySelector("option") === nextModel];
    dynamic.value = "changed-tier"; nextModel.value = "changed-model";
    return [initial, reflected, without, textChanged, replacement, select.value, select.querySelector("option:checked") === dynamic, nextModel.getAttribute("value")];
  },
  "an option reflects its own disabled attribute without changing its selected choice"(document, root, AbortController, MutationObserver, Option) {
    const detached = new Option("Detached", "d");
    const initial = [detached.disabled, detached.getAttribute("disabled"), detached.hasAttribute("disabled")];
    detached.setAttribute("disabled", "false");
    const attribute = [detached.disabled, detached.getAttribute("disabled"), detached.matches("[disabled]")];
    detached.disabled = true;
    const property = [detached.disabled, detached.getAttribute("disabled")];
    detached.disabled = false;
    const clear = [detached.disabled, detached.hasAttribute("disabled"), detached.getAttribute("disabled")];
    root.innerHTML = '<select><option disabled="blocked" value="a">A</option><option value="b">B</option><option value="c">C</option></select>';
    const select = root.firstElementChild, [a,b,c] = [...select.options];
    const parsed = [a.disabled, a.getAttribute("disabled"), b.disabled, select.value, select.querySelector("option:checked") === b];
    b.disabled = true;
    const retained = [b.disabled, select.value, select.querySelector("option:checked") === b];
    select.value = "a";
    const explicit = [select.value, select.querySelector("option:checked") === a];
    a.removeAttribute("disabled"); b.disabled = false;
    const reenabled = [a.disabled, b.disabled, c.disabled, select.value, select.querySelector("option:checked") === a];
    a.remove(); const fallback = [select.value, select.querySelector("option:checked") === b];
    select.innerHTML = '<option disabled value="x">X</option><option disabled value="y">Y</option>';
    const [x,y] = [...select.options];
    const allDisabled = [x.disabled, y.disabled, select.value, select.querySelector("option:checked")];
    y.disabled = false;
    const noChoiceReenabled = [y.disabled, select.value, select.querySelector("option:checked") === y];
    select.innerHTML = '<option disabled selected value="x">X</option><option value="y">Y</option>';
    const [selected,other] = [...select.options];
    const disabledSelected = [selected.disabled, other.disabled, select.value, select.querySelector("option:checked") === selected];
    return [initial, attribute, property, clear, parsed, retained, explicit, reenabled, fallback, allDisabled, noChoiceReenabled, disabledSelected];
  },
  "portable option disabled changes preserve an existing selection and permit all-disabled no choice"(document, root, AbortController, MutationObserver, Option) {
    const detached = new Option("Detached", "d");
    const initial = [detached.disabled, detached.getAttribute("disabled"), detached.hasAttribute("disabled")];
    detached.setAttribute("disabled", "false");
    const attribute = [detached.disabled, detached.getAttribute("disabled"), detached.matches("[disabled]")];
    detached.disabled = true;
    const property = [detached.disabled, detached.getAttribute("disabled")];
    detached.disabled = false;
    const clear = [detached.disabled, detached.hasAttribute("disabled"), detached.getAttribute("disabled")];
    root.innerHTML = '<select><option disabled="blocked" value="a">A</option><option value="b">B</option><option value="c">C</option></select>';
    const select = root.firstElementChild, [a,b,c] = [...select.options];
    const parsed = [a.disabled, a.getAttribute("disabled"), b.disabled, select.value, select.querySelector("option:checked") === b];
    b.disabled = true;
    const retained = [b.disabled, select.value, select.querySelector("option:checked") === b];
    select.value = "a";
    const explicit = [select.value, select.querySelector("option:checked") === a];
    a.removeAttribute("disabled"); b.disabled = false;
    const reenabled = [a.disabled, b.disabled, c.disabled, select.value, select.querySelector("option:checked") === a];
    a.remove(); const fallback = [select.value, select.querySelector("option:checked") === b];
    select.innerHTML = '<option disabled value="x">X</option><option disabled value="y">Y</option>';
    const [x,y] = [...select.options];
    const allDisabled = [x.disabled, y.disabled, select.value, select.querySelector("option:checked")];
    select.innerHTML = '<option disabled selected value="x">X</option><option value="y">Y</option>';
    const [selected,other] = [...select.options];
    const disabledSelected = [selected.disabled, other.disabled, select.value, select.querySelector("option:checked") === selected];
    return [initial, attribute, property, clear, parsed, retained, explicit, reenabled, fallback, allDisabled, disabledSelected];
  },
  "options is always what a select offers now, and no array"(document, root, AbortController, MutationObserver, Option) {
    const a = document.createElement("select"), {options} = a, before = [options.length, a.value], one = new Option("One", "1"), two = new Option("Two", "2");
    a.replaceChildren(one, two);
    return [before, options === a.options, options.length, options[0] === one, options[1] === two, options[2] === undefined, [...options].map((option) => option.value), Array.isArray(options)];
  },
  "a select whose choice is gone takes its first option"(document, root, AbortController, MutationObserver, Option) {
    const a = document.createElement("select"), seen = [], option = (value) => new Option(value.toUpperCase(), value), see = () => { seen.push(a.value); };
    a.value = "b"; see();
    a.append(option("a"), option("b")); see();
    a.value = "b"; a.append(option("c")); see();
    a.replaceChildren(option("d"), option("b")); see();
    a.prepend(option("e")); see();
    a.value = "none of them"; see();
    a.append(option("f")); see();
    a.value = "b"; [...a.options].find((one) => one.value === "b").remove(); see();
    a.replaceChildren(); see();
    return seen;
  },
  "a select offers the options of its groups in their place"(document, root) {
    const a = document.createElement("select"), seen = [];
    root.append(a);
    a.innerHTML = `<option value="z">z</option><optgroup label="T"><option value="a">a</option><option value="b" selected>b</option></optgroup><optgroup label="M"><option value="c">c</option></optgroup>`;
    seen.push([a.value, a.options.length, [...a.options].map((option) => option.value).join(), a.children.length], a.options[1] === a.children[1].children[0]);
    a.value = "c";
    seen.push(a.value);
    a.innerHTML = `<optgroup label="T"><option value="a">a</option><option value="b">b</option></optgroup>`;
    seen.push([a.value, [...a.options].map((option) => option.value).join()]);
    a.innerHTML = `<option value="a" selected>a</option><option value="b" selected>b</option>`;
    seen.push(a.value);
    a.value = "a";
    seen.push([a.value, a.options[1].getAttribute("selected")]);
    return seen;
  },
  "a select can be disabled, and keeps its choice"(document, root) {
    const a = document.createElement("select"), before = a.disabled;
    root.append(a);
    a.innerHTML = `<option value="a">a</option><option value="b">b</option>`;
    a.disabled = true;
    a.value = "b";
    const during = [a.disabled, a.value, a.matches("[disabled]")];
    a.disabled = false;
    return [before, ...during, a.matches("[disabled]")];
  },
  async "a native button disabled while focused suppresses clicks through reenable"(document, root, AbortController, MutationObserver, Option, later, edit, frame) {
    root.innerHTML = '<button type="button">Stop</button>';
    const stop = root.firstElementChild, seen = [];
    stop.onclick = () => { seen.push("click"); stop.disabled = true; };
    stop.focus(); const focusedBefore = document.activeElement === stop;
    stop.click(); const immediate = stop.disabled;
    await Promise.resolve(); const microtask = stop.disabled;
    await frame(); const framed = stop.disabled;
    await later(); const settled = stop.disabled;
    // The actual focus can now differ by browser and timing. This contract
    // observes disabled state and click suppression, not that focus.
    stop.focus(); stop.click(); const refused = stop.disabled;
    stop.disabled = false; const enabled = !stop.disabled;
    stop.focus(); const refocused = document.activeElement === stop;
    return [focusedBefore, immediate, microtask, framed, settled, refused, enabled, refocused, seen];
  },
  "explicit focus can move to another native button with no focus listeners"(document, root) {
    root.innerHTML = '<button type="button">Stop</button><button type="button">Next</button>';
    const [stop, next] = [...root.children];
    stop.focus(); stop.disabled = true;
    next.focus(); const moved = document.activeElement === next;
    stop.disabled = false; stop.focus();
    return [moved, document.activeElement === stop, stop.disabled];
  },
  "a control written as disabled is, and hears no click"(document, root) {
    root.innerHTML = `<button type="button" disabled>x</button><select disabled></select>`;
    const [a, b] = root.children, before = a.disabled;
    let heard = 0;
    a.addEventListener("click", () => { heard += 1; });
    a.click();
    const first = heard;
    a.disabled = false;
    a.click();
    return [before, first, a.disabled, heard, b.disabled];
  },
  "a button shows and hides the popover it names, after its click is heard"(document, root) {
    root.innerHTML = `<button type="button" popovertarget="p">x</button><div popover="auto" id="p"><button type="button" popovertarget="p" popovertargetaction="hide">c</button></div>`;
    const [a, p] = root.children, close = p.children[0], open = () => p.matches(":popover-open"), heard = [], seen = [open()];
    a.addEventListener("click", () => { heard.push(open()); });
    a.click();
    seen.push([...heard], open());
    close.click();
    seen.push(open());
    close.click();
    seen.push(open());
    a.click();
    a.click();
    return [...seen, heard, open()];
  },
  "a popover stays as it is for a prevented click, a disabled button, and one that names nothing"(document, root) {
    root.innerHTML = `<button type="button" popovertarget="p">x</button><button type="button" disabled popovertarget="p">y</button><button type="button" popovertarget="gone">z</button><div popover="auto" id="p"></div>`;
    const [a, b, c, p] = root.children;
    a.addEventListener("click", (event) => event.preventDefault());
    return [a, b, c].map((button) => { button.click(); return p.matches(":popover-open"); });
  },
  "a submit button tells its form, after its own click is heard"(document, root) {
    root.innerHTML = `<form><input type="number" min="1" value="1"><button type="submit">a</button><button type="button">b</button><button>c</button></form>`;
    const form = root.children[0], [, a, b, c] = form.children, seen = [form.onsubmit];
    let stop = false;
    form.onsubmit = (event) => { seen.push([event.type, event.target === form, event.currentTarget === form]); event.preventDefault(); };
    a.addEventListener("click", (event) => { seen.push("click"); if (stop) event.preventDefault(); });
    a.click(); seen.push("clicked");
    b.click(); seen.push("plain button");
    c.click(); seen.push("button of no type");
    a.disabled = true; a.click(); seen.push("disabled");
    a.disabled = false; stop = true; a.click(); seen.push("prevented");
    stop = false; form.remove(); a.click(); seen.push("detached");
    return seen;
  },
  "optional empty datetime-local and multiple file fields do not prevent submit"(document, root) {
    root.innerHTML = '<form><div hidden><input id="when" type="datetime-local" value=""></div><input id="files" type="file" accept="image/*" multiple hidden><button type="submit">Save</button></form>';
    const form = root.querySelector("form"), when = root.querySelector("#when"), files = root.querySelector("#files"), save = root.querySelector("button"), seen = [];
    save.addEventListener("click", () => seen.push("click"));
    form.onsubmit = (event) => { event.preventDefault(); seen.push([event.type, event.target === form, when.type, when.value, files.type, files.value, files.hasAttribute("multiple"), files.getAttribute("accept")]); };
    save.click();
    return seen;
  },
  "a field can be read only, and still be given a value"(document, root) {
    root.innerHTML = `<input value="a"><textarea></textarea>`;
    const [a, b] = root.children, before = a.readOnly;
    a.readOnly = true;
    a.value = "b";
    const during = [a.readOnly, a.value, a.matches("[readonly]")];
    a.readOnly = false;
    return [before, ...during, a.readOnly, b.readOnly];
  },
  "a text area has its own text until it is given a value"(document, root) {
    root.innerHTML = `<textarea>one\ntwo</textarea>`;
    const [a] = root.children, before = a.value;
    a.value = "z";
    return [before, a.value, a.textContent];
  },
  "insertAdjacentHTML at the end leaves what is there"(document, root) {
    root.innerHTML = `<table><tbody><tr><td>1</td></tr></tbody></table>`;
    const body = root.querySelector("tbody"), first = body.children[0];
    body.insertAdjacentHTML("beforeend", `<tr class="p" data-k="x"><td>2</td><td>3</td></tr>`);
    const [, second] = body.children;
    return [body.children.length, body.children[0] === first, second.className, second.children.length, second.dataset.k, body.textContent];
  },
  "insertAdjacentHTML before an element keeps the order, and what is there"(document, root) {
    root.innerHTML = `<table><tbody><tr><td>a</td></tr><tr id="c"><td>c</td></tr></tbody></table>`;
    const body = root.querySelector("tbody"), [first, last] = body.children;
    last.insertAdjacentHTML("beforebegin", `<tr id="b1"><td>1</td></tr> <tr id="b2"><td>b2</td></tr>`);
    const [, one, two] = body.children;
    return [body.textContent.replace(" ", ""), body.children[3] === last, last.previousElementSibling.id, two.previousElementSibling.id, one.previousElementSibling === first, first.previousElementSibling, first.textContent, root.previousElementSibling];
  },
  "afterend puts new elements right after one, before the next"(document, root) {
    root.innerHTML = `<div id="w"><span id="a">1</span><span id="c">3</span></div>`;
    const wrap = root.querySelector("#w"), a = root.querySelector("#a");
    a.insertAdjacentHTML("afterend", `<span id="b">2</span>`);
    return [wrap.children.length, [...wrap.children].map((one) => one.id), a.nextElementSibling.id];
  },
  "a deep copy has all that is written, hears nothing, and is on its own"(document, root) {
    root.innerHTML = `<div id="a" class="x y" data-k="v" title="t" aria-label="l" hidden>one<p>two</p></div>`;
    const [a] = root.children;
    let heard = 0;
    a.onclick = () => { heard += 1; };
    a.addEventListener("click", () => { heard += 1; });
    const b = a.cloneNode(true);
    const first = [b !== a, b.isConnected, b.parentNode, b.id, b.className, b.dataset.k, b.title, b.getAttribute("aria-label"), b.hidden, b.textContent, b.children.length, b.children[0] === a.children[0], b.onclick];
    b.click();
    b.children[0].textContent = "changed";
    b.dataset.k = "w";
    b.classList.add("z");
    return [first, heard, a.textContent, a.dataset.k, a.className, root.children.length];
  },
  "outerHTML puts new elements in the place of one, which leaves with all it has"(document, root) {
    root.innerHTML = `<table><tbody><tr id="a"><td>1</td></tr><tr id="b"><td><button>x</button></td></tr><tr id="c"><td>3</td></tr></tbody></table>`;
    const body = root.querySelector("tbody"), [a, b, c] = body.children;
    b.querySelector("button").focus();
    b.outerHTML = `<tr id="n"><td>new</td></tr>`;
    return [body.children.length, body.children[0] === a, body.children[1].id, body.children[2] === c, b.isConnected, b.id, b.textContent, b.parentNode, body.textContent, document.activeElement === document.body];
  },
  async "a closed dialog tells so later, and once for each time"(document, root, AbortController, MutationObserver, Option, later) {
    const dialog = document.createElement("dialog"), seen = [dialog.onclose];
    root.append(dialog);
    dialog.onclose = (event) => { seen.push([event.type, event.currentTarget === dialog, event.target === dialog, dialog.open]); };
    dialog.showModal();
    dialog.close();
    seen.push("closed");
    await later();
    dialog.close();
    await later();
    seen.push("closed again");
    dialog.showModal();
    dialog.close();
    dialog.showModal();
    await later();
    return seen;
  },
  async "a close listener is told later too"(document, root, AbortController, MutationObserver, Option, later) {
    const dialog = document.createElement("dialog"), seen = [];
    root.append(dialog);
    dialog.addEventListener("close", () => { seen.push(dialog.open); });
    dialog.showModal();
    dialog.close();
    seen.push("closed");
    await later();
    return seen;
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
  "data attributes and dataset are one reflected state"(document, root) {
    root.innerHTML = '<div data-theme="light" data-accent-tone="blue"></div>';
    const node = root.firstElementChild;
    const initial = [node.dataset.theme, node.dataset.accentTone, node.getAttribute("data-theme"), root.querySelector('[data-theme="light"]') === node];
    node.setAttribute("data-theme", "dark");
    const changed = [node.dataset.theme, node.getAttribute("data-theme"), node.matches('[data-theme="dark"]')];
    node.dataset.accentTone = "green";
    const reflected = [node.getAttribute("data-accent-tone"), node.hasAttribute("data-theme")];
    node.removeAttribute("data-theme"); delete node.dataset.accentTone;
    return [initial, changed, reflected, node.dataset.theme === undefined, node.getAttribute("data-theme"), node.hasAttribute("data-accent-tone"), root.querySelector("[data-theme]")];
  },
  "dataset dash digit and consecutive dash spellings round trip independently"(document, root) {
    root.innerHTML = '<div data-test-1="one" data--foo="two" data-a--b="three"></div><div></div>';
    const [node, other] = [...root.children];
    const initial = [node.dataset["test-1"], node.dataset.Foo, node.dataset["a-B"], other.dataset.Foo === undefined, other.getAttribute("data-test-1")];
    node.dataset["test-1"] = 7; node.dataset.Foo = 0; node.setAttribute("data-a--b", "changed"); other.dataset.Foo = "other";
    const reflected = [node.getAttribute("data-test-1"), node.getAttribute("data--foo"), node.dataset["a-B"], root.querySelector('[data-test-1="7"]') === node, root.querySelector('[data--foo="other"]') === other];
    node.removeAttribute("data-test-1"); delete node.dataset.Foo; delete node.dataset["a-B"];
    return [initial, reflected, [node.dataset["test-1"] === undefined, node.dataset.Foo === undefined, node.getAttribute("data-a--b"), node.hasAttribute("data--foo"), other.dataset.Foo, other.getAttribute("data--foo")]];
  },
  "input type reflects recognized modes and unknown defaults to text"(document, root) {
    root.innerHTML = '<input type="not-a-mode"><input type="number" value="1"><input type="file" value="not-a-path">';
    const [unknown, number, file] = [...root.children];
    const before = [unknown.type, unknown.getAttribute("type"), number.type, number.value, file.type, file.value];
    unknown.type = "TEXT"; file.value = "";
    return [before, unknown.type, unknown.getAttribute("type"), file.value];
  },
  "parsed form controls reflect their names, types and values"(document, root) {
    root.innerHTML = '<form><input id="r" type="radio" name="mode" value="local" checked><input id="c" type="checkbox" name="enabled"><input id="t" name="url" value="some text"><select name="provider"><option value="a">A</option><option value="b" selected>B</option></select></form>';
    const [r, c, t, select] = [...root.querySelector("form").children];
    const initial = [r.name, r.type, r.value, r.getAttribute("value"), r.checked, c.name, c.value, c.getAttribute("value"), c.checked, t.name, t.value, t.getAttribute("value"), select.name, select.value, root.querySelector('input[name="mode"][value="local"]:checked') === r, root.querySelector("option:checked").value];
    r.value = "cloud"; t.value = "new";
    return [initial, r.getAttribute("value"), t.getAttribute("value"), root.querySelector('input[value="cloud"]') === r];
  },
  "programmatic radio and checkbox writes have current state without events"(document, root) {
    root.innerHTML = '<form id="f"><input id="a" type="radio" name="mode" checked><input id="b" type="radio" name="mode"><input id="other" type="radio" name="other" checked><input id="c" type="checkbox" name="mode"></form><form><input id="d" type="radio" name="mode" checked></form>';
    const [a,b,o,c,d] = ["a","b","other","c","d"].map((id) => root.querySelector("#" + id)), seen = [];
    root.querySelector("#f").addEventListener("input", (event) => seen.push(event.type));
    root.querySelector("#f").addEventListener("change", (event) => seen.push(event.type));
    const state = () => [a.checked,b.checked,o.checked,c.checked,d.checked,Array.from(root.querySelectorAll("input:checked"), (one) => one.id).join(",")];
    const before = state(); b.checked = true; c.checked = true; const selected = state(); b.checked = false;
    return [before, selected, state(), a.hasAttribute("checked"), b.hasAttribute("checked"), seen];
  },
  "last checked radio in parsed same-form name group wins"(document, root) {
    root.innerHTML = '<form><input id="a" type="radio" name="m" checked><input id="b" type="radio" name="m" checked></form><input id="c" type="radio" name="m" checked>';
    return [...root.querySelectorAll("input")].map((r) => [r.id, r.checked, r.hasAttribute("checked")]);
  },
  "native checkable click preactivates and bubbles input then change"(document, root) {
    root.innerHTML = '<form><input id="a" type="radio" name="m" checked><input id="b" type="radio" name="m"><input id="c" type="checkbox" name="enabled"><input id="d" type="checkbox" disabled></form>';
    const form = root.querySelector("form"), [a,b,c,d] = [...form.children], seen = [];
    for (const one of [b,c,d]) one.addEventListener("click", (event) => seen.push(["click", one.id, one.checked, a.checked, event.target === one, event.currentTarget === one]));
    for (const kind of ["input","change"]) form.addEventListener(kind, (event) => seen.push([event.type, event.target.id, event.target.checked, event.currentTarget === form]));
    b.click(); b.click(); c.click(); c.click(); d.click();
    return [seen,[a.checked,b.checked,c.checked,d.checked]];
  },
  "cancelling native checkable click restores group and suppresses input change"(document, root) {
    root.innerHTML = '<form><input id="a" type="radio" name="m" checked><input id="b" type="radio" name="m"><input id="c" type="checkbox" checked></form>';
    const form = root.querySelector("form"), [a,b,c] = [...form.children], seen = [];
    form.addEventListener("click", (event) => {
      seen.push([event.target.id,a.checked,b.checked,c.checked,event.currentTarget === form]);
      event.preventDefault();
    });
    form.addEventListener("input", () => seen.push("input"));
    form.addEventListener("change", () => seen.push("change"));
    b.click(); c.click();
    return [seen,[a.checked,b.checked,c.checked]];
  },
  "novalidate submit follows click despite empty required and invalid URL fields"(document, root) {
    root.innerHTML = '<form novalidate><input required><input type="url" required value="not a url"><button>Save</button><button disabled>Disabled</button></form>';
    const form = root.querySelector("form"), [text,url,save,disabled] = [...form.children], seen = [];
    save.addEventListener("click", () => seen.push("click"));
    disabled.addEventListener("click", () => seen.push("disabled"));
    form.onsubmit = (event) => { seen.push([event.type, event.target === form, event.currentTarget === form, text.value, url.value]); event.preventDefault(); };
    save.click(); disabled.click();
    return [form.noValidate,seen];
  },
  async "native text and select edits give the form the edited named control"(document, root, AbortController, MutationObserver, Option, later, edit) {
    root.innerHTML = '<form><input id="uiproof-edit-text" name="url" value="before"><select id="uiproof-edit-select" name="provider"><option value="a">A</option><option value="b">B</option></select></form>';
    const form = root.querySelector("form"), [text, select] = [...form.children], seen = [];
    form.addEventListener("input", (event) => seen.push([event.type, event.target.name, event.target.value, event.currentTarget === form]));
    // A text edit commits at focus loss; the contract makes no claim about
    // that timing. Only the select's synchronous change is asserted.
    select.addEventListener("change", (event) => seen.push([event.type,event.target.name,event.target.value,event.currentTarget === select]));
    await edit(text, "after"); await edit(select, "b");
    return [seen,text.value,select.value];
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
  "innerHTML parses the emitted elements, attributes and text": [1, true, "Profile & more", "conv-1", "Open & view", "probe", "none"],
  "a dialog opens and closes": [false, true, false, false],
  "querySelectorAll lists every match below the document in order": "t1,t2",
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
  "a select keeps its chosen value": ["recent", "tool", "recent"],
  "input and textarea placeholder reflect their own attributes independently of value": [["",null,"typed","initial","initial","note"],["Filter models by name or provider","Filter models by name or provider",true,"typed","Line one\nLine two","Line one\nLine two","note"],["literal attribute","typed","",false,"note"],["","",true,"again","again"],["",null,false,"typed"]],
  "an option made from a label and a value has both": ["Two words", "v", "v", "  Two  words ", false, "None", "", "", "Own text", "Own text", null],
  "option value reflects its attribute without changing selected choice": [["old","Named chosen",null,"selected","Named chosen",true,"model-a","Model B"],["tier-a","tier-a",true,"17","",""],["Named chosen","Named chosen","","Model B",null],"New name",["new-tier","new-tier","new-tier",true,"new-model",true],"changed-tier",true,"changed-model"],
  "an option reflects its own disabled attribute without changing its selected choice": [[false,null,false],[true,"false",true],[true,""],[false,false,null],[true,"blocked",false,"b",true],[true,"b",true],["a",true],[false,false,false,"a",true],["b",true],[true,true,"",null],[false,"y",true],[true,false,"x",true]],
  "portable option disabled changes preserve an existing selection and permit all-disabled no choice": [[false,null,false],[true,"false",true],[true,""],[false,false,null],[true,"blocked",false,"b",true],[true,"b",true],["a",true],[false,false,false,"a",true],["b",true],[true,true,"",null],[true,false,"x",true]],
  "options is always what a select offers now, and no array": [[0, ""], true, 2, true, true, true, ["1", "2"], false],
  "a select whose choice is gone takes its first option": ["", "a", "b", "d", "d", "", "e", "e", ""],
  "a select offers the options of its groups in their place": [["b", 4, "z,a,b,c", 3], true, "c", ["a", "a,b"], "b", ["a", ""]],
  "a select can be disabled, and keeps its choice": [false, true, "b", true, false],
  "a native button disabled while focused suppresses clicks through reenable": [true,true,true,true,true,true,true,true,["click"]],
  "explicit focus can move to another native button with no focus listeners": [true,true,false],
  "a control written as disabled is, and hears no click": [true, 0, false, 1, true],
  "a button shows and hides the popover it names, after its click is heard": [false, [false], true, false, false, [false, false, true], false],
  "a popover stays as it is for a prevented click, a disabled button, and one that names nothing": [false, false, false],
  "a submit button tells its form, after its own click is heard": [null, "click", ["submit", true, true], "clicked", "plain button", ["submit", true, true], "button of no type", "disabled", "click", "prevented", "click", "detached"],
  "optional empty datetime-local and multiple file fields do not prevent submit": ["click",["submit",true,"datetime-local","","file","",true,"image/*"]],
  "a field can be read only, and still be given a value": [false, true, "b", true, false, false],
  "a text area has its own text until it is given a value": ["one\ntwo", "z", "one\ntwo"],
  "insertAdjacentHTML at the end leaves what is there": [2, true, "p", 2, "x", "123"],
  "insertAdjacentHTML before an element keeps the order, and what is there": ["a1b2c", true, "b2", "b1", true, null, "a", null],
  "afterend puts new elements right after one, before the next": [3, ["a", "b", "c"], "b"],
  "a deep copy has all that is written, hears nothing, and is on its own": [[true, false, null, "a", "x y", "v", "t", "l", true, "onetwo", 1, false, null], 0, "onetwo", "v", "x y", 1],
  "outerHTML puts new elements in the place of one, which leaves with all it has": [3, true, "n", true, false, "b", "x", null, "1new3", true],
  "a closed dialog tells so later, and once for each time": [null, "closed", ["close", true, true, false], "closed again", ["close", true, true, true]],
  "a close listener is told later too": ["closed", false],
  "an input keeps its text, and select leaves it": ["", "5", false, undefined, true],
  "an image's words are read back": ["", "Image 1", "Click"],
  "a text area keeps its text and its lines, and takes the focus": ["", "one\ntwo", "", true],
  "data attributes and dataset are one reflected state": [["light","blue","light",true],["dark","dark",true],["green",true],true,null,false,null],
  "dataset dash digit and consecutive dash spellings round trip independently": [["one","two","three",true,null],["7","0","changed",true,true],[true,true,null,false,"other","other"]],
  "input type reflects recognized modes and unknown defaults to text": [["text","not-a-mode","number","1","file",""],"text","TEXT",""],
  "parsed form controls reflect their names, types and values": [["mode","radio","local","local",true,"enabled","on",null,false,"url","some text","some text","provider","b",true,"b"],"cloud","some text",true],
  "programmatic radio and checkbox writes have current state without events": [[true,false,true,false,true,"a,other,d"],[false,true,true,true,true,"b,other,c,d"],[false,false,true,true,true,"other,c,d"],true,false,[]],
  "last checked radio in parsed same-form name group wins": [["a",false,true],["b",true,true],["c",true,true]],
  "native checkable click preactivates and bubbles input then change": [[["click","b",true,false,true,true],["input","b",true,true],["change","b",true,true],["click","b",true,false,true,true],["click","c",true,false,true,true],["input","c",true,true],["change","c",true,true],["click","c",false,false,true,true],["input","c",false,true],["change","c",false,true]],[false,true,false,false]],
  "cancelling native checkable click restores group and suppresses input change": [[["b",false,true,true,true],["c",true,false,false,true]],[true,false,true]],
  "novalidate submit follows click despite empty required and invalid URL fields": [true,["click",["submit",true,true,"","not a url"]]],
  "native text and select edits give the form the edited named control": [[["input","url","after",true],["input","provider","b",true],["change","provider","b",true]],"after","b"],
  "only elements have classes and match selectors": [["undefined", "undefined"], ["undefined", "undefined"], ["object", "function"]],
};

// This exact strict browser observation is deliberately retained in cases and
// expected. It is not a portable model promise: the default model must refuse
// at the first engine-dependent selectedness transition, never claim a pass.
export const modelRefusals = Object.freeze({
  "an option reflects its own disabled attribute without changing its selected choice": "automatic selection when an all-disabled select is re-enabled is not portable in uiproof.primitives/21",
});
