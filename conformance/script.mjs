// The held-reply script: a page, a server that holds every reply, and the steps
// of the reopened row. It starts no process and needs nothing but Node.
import {createHash} from "node:crypto";
import {createServer} from "node:http";

const WAIT = 20000;

// Records facts the host cannot colour: the DOM when each request leaves, every
// DOM mutation, and how many replies have been handled.
const recorder = `
  window.lane = {delivered: 0, mutations: 0, atRequest: []};
  window.look = () => {
    const button = document.getElementById("row"), children = document.getElementById("children");
    return {
      expanded: button.getAttribute("aria-expanded"), busy: button.getAttribute("aria-busy"),
      visible: children.checkVisibility(),
      lines: [...children.children].map((line) => line.getAttribute("role") + ": " + line.textContent),
    };
  };
  const send = window.fetch;
  window.fetch = (...args) => {
    if (document.getElementById("row")?.disabled === false) lane.atRequest.push(look());
    // The held-reply fixture requires two independent network requests for
    // the very same resource, not the browser's default cache coalescing.
    // Preserve the URL and all transport options except the cache mode.
    // This measures reopened-row effects, not default-cache behavior.
    if (args[0] === new URL("/children?row=activity", location.href).href) {
      return send(args[0], {...args[1], cache: "no-store"});
    }
    return send(...args);
  };
  window.addEventListener("uiproof-delivered", () => { lane.delivered += 1; });
`;
const pageHTML = `<!doctype html><html lang="en"><meta charset="utf-8"><title>row</title>
<button id="row" disabled aria-expanded="false" aria-busy="false" aria-controls="children">Activity</button>
<div id="children" hidden></div>
<script>${recorder}
  new MutationObserver((records) => { lane.mutations += records.length; })
    .observe(document.body, {subtree: true, childList: true, attributes: true, characterData: true});
</script>
<script src="/wasm_exec.js"></script>
<script>
  const program = new Go();
  WebAssembly.instantiateStreaming(fetch("/host.wasm"), program.importObject).then((made) => program.run(made.instance));
</script></html>`;

// serve holds every reply until the script delivers it. Openings of the one row
// are told apart only by the order in which their requests came.
async function serve(wasm, wasmExec) {
  const openings = [], urls = [], waiting = [];
  const server = createServer((request, response) => {
    const send = (type, body) => response.writeHead(200, {"Content-Type": type, "Cache-Control": "no-store"}).end(body);
    if (request.url === "/") return send("text/html", pageHTML);
    if (request.url === "/host.wasm") return send("application/wasm", wasm);
    if (request.url === "/wasm_exec.js") return send("text/javascript", wasmExec);
    if (!request.url.startsWith("/children")) return response.writeHead(404).end();
    response.writeHead(200, {"Content-Type": "application/json", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"});
    response.flushHeaders();
    openings.push(response);
    urls.push(request.url);
    waiting.splice(0).forEach((check) => check());
  });
  await new Promise((done) => server.listen(0, "127.0.0.1", done));
  return {
    url: `http://127.0.0.1:${server.address().port}/`, urls,
    async arrived(count) {
      const late = AbortSignal.timeout(WAIT);
      while (openings.length < count) {
        await new Promise((done, fail) => {
          waiting.push(done);
          late.addEventListener("abort", () => fail(new Error(`request ${count} did not arrive`)), {once: true});
        });
      }
    },
    deliver: (n) => openings[n - 1].write(`${JSON.stringify(`children A${n}`)}\n`),
    close() { server.closeAllConnections(); server.close(); },
  };
}

const collapsed = {expanded: "false", busy: "false", visible: false, lines: []};
const busy = {expanded: "true", busy: "true", visible: true, lines: ["status: Loading child activity…"]};
const shows = (text) => ({expanded: "true", busy: "false", visible: true, lines: [`listitem: ${text}`]});

class Mismatch extends Error {}

// script is the reopened-row scenario of the model. It returns what was seen,
// and stops at the first step that differs.
async function script(page, server) {
  const steps = [], pictures = {};
  let requests = 0, delivered = 0;
  // Observe only counts for the actual local held-request endpoint.
  // No URL, response body, extra request or waiting is added.
  const childURL = new URL("/children", server.url).href;
  let browserRequests = 0, browserRequestFailures = 0;
  page.on("request", (request) => {
    if (request.url().startsWith(childURL)) browserRequests += 1;
  });
  page.on("requestfailed", (request) => {
    if (request.url().startsWith(childURL)) browserRequestFailures += 1;
  });
  const twoFrames = () => page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  const step = async (name, want, act, {silent = false} = {}) => {
    const before = await page.evaluate(() => lane.mutations);
    await act();
    await twoFrames();
    const seen = await page.evaluate(() => ({dom: look(), mutations: lane.mutations, atRequest: lane.atRequest}));
    const mutations = seen.mutations - before;
    steps.push({step: name, dom: seen.dom, mutations});
    const wrong = [];
    if (JSON.stringify(seen.dom) !== JSON.stringify(want)) wrong.push(`the DOM is ${JSON.stringify(seen.dom)}, not ${JSON.stringify(want)}`);
    if (silent && mutations !== 0) wrong.push(`${mutations} DOM mutation(s) for a reply that must do nothing`);
    if (seen.atRequest.length !== requests) wrong.push(`${seen.atRequest.length} request(s) left the page, not ${requests}`);
    if (seen.atRequest.some((dom) => JSON.stringify(dom) !== JSON.stringify(busy))) wrong.push("a request left before the busy row was in the DOM");
    if (wrong.length) throw Object.assign(new Mismatch(wrong.join("; ")), {step: name, steps});
  };
  const click = () => page.click("#row", {timeout: WAIT});
  const open = async () => {
    await click();
    try {
      await server.arrived(++requests);
    } catch (error) {
      // The same timeout and the same not-observed failure. Only attach
      // the counts already recorded at the instant of failure.
      error.message += `; browser request events ${browserRequests}, browser request failures ${browserRequestFailures}, server arrivals ${server.urls.length}`;
      throw error;
    }
  };
  const deliver = (n) => async () => {
    server.deliver(n);
    delivered += 1;
    await page.waitForFunction((count) => lane.delivered >= count, delivered, {timeout: WAIT});
  };
  const picture = async (name) => { pictures[name] = createHash("sha256").update(await page.screenshot()).digest("hex"); };

  await page.goto(server.url, {timeout: WAIT});
  await page.waitForFunction(() => document.getElementById("row").disabled === false, null, {timeout: WAIT});
  await picture("collapsed");
  await step("open A1", busy, open);
  await picture("busy");
  await step("close", collapsed, click);
  await step("reopen as A2", busy, open);
  if (server.urls[0] !== server.urls[1]) throw new Error("the openings asked for different resources, so the script shows nothing");
  await step("deliver A1 late", busy, deliver(1), {silent: true});
  await step("deliver A2", shows("children A2"), deliver(2));
  await picture("loaded");
  await step("repeat A1", shows("children A2"), deliver(1), {silent: true});
  await step("repeat A2", shows("children A2"), deliver(2), {silent: true});
  if (new Set(Object.values(pictures)).size !== 3) throw Object.assign(new Mismatch("screenshots of the collapsed, busy and loaded row are not all different"), {step: "pictures", steps});
  return {steps, pictures};
}

// attempt runs the script once against one host.
export async function attempt(browser, wasm, wasmExec) {
  const server = await serve(wasm, wasmExec);
  const context = await browser.newContext({viewport: {width: 400, height: 200}});
  try {
    return {conforms: true, ...await script(await context.newPage(), server)};
  } catch (error) {
    if (!(error instanceof Mismatch)) throw error;
    return {conforms: false, failed: error.step, because: error.message, steps: error.steps};
  } finally {
    await context.close();
    server.close();
  }
}

// primitives runs the contract that source proofs rely on against the engine's
// own document, and returns the promises it does not keep.
export async function primitives(browser, cases, expected, observe = () => {}) {
  const broken = [];
  const casesContext = await browser.newContext();
  try {
    const page = await casesContext.newPage();
    await page.exposeFunction("__uiproofEdit", async (id, value) => {
      if (id === "uiproof-edit-text") await page.locator("#uiproof-edit-text").fill(value);
      else if (id === "uiproof-edit-select") await page.locator("#uiproof-edit-select").selectOption(value);
      else throw new Error("the primitive edit case must name its actual control");
    });
    for (const [name, run] of Object.entries(cases)) {
      const got = JSON.stringify(await page.evaluate(`(() => {
        const [run] = Object.values({${run}}), root = document.createElement("div");
        document.body.replaceChildren(root);
        return run(document, root, AbortController, MutationObserver, Option, () => new Promise((done) => setTimeout(done, 50)), (element, value) => window.__uiproofEdit(element.id, value), () => new Promise((done) => requestAnimationFrame(done)));
      })()`));
      if (name === "an option reflects its own disabled attribute without changing its selected choice") {
        observe("strictOptionSelectedness", JSON.parse(got));
      }
      if (got !== JSON.stringify(expected[name])) broken.push({name, got});
    }
  } finally {
    await casesContext.close();
  }
  // The physical validation/focus observations are independent of the
  // preceding cases. Shared-context runs have observed unstable focus timing;
  // run these assertions from a separate equivalent fresh browser context.
  // No check, case ordering, or event assertion changes.
  const context = await browser.newContext();
  try {
    const page = await context.newPage();
    // The host intentionally refuses validation rather than modelling it.
    // Prove separately that the actual browser does NOT submit this form;
    // source/source.test.mjs asserts the corresponding contract refusal.
    const guarded = await page.evaluate(() => {
      const root = document.createElement("div");
      document.body.replaceChildren(root);
      root.innerHTML = '<form><input required><input type="url" value="not a url"><button>Save</button></form>';
      const form = root.querySelector("form"), button = root.querySelector("button"), seen = [];
      button.addEventListener("click", () => seen.push("click"));
      form.addEventListener("submit", (event) => { event.preventDefault(); seen.push("submit"); });
      button.click();
      return seen;
    });
    if (JSON.stringify(guarded) !== JSON.stringify(["click"])) broken.push({name: "validating form refuses invalid submission", got: JSON.stringify(guarded)});
    // The proof driver does not simulate native focus timing. Observe the
    // synchronous setter separately: the later blur is not a stable promise.
    const setter = await page.evaluate(() => {
      document.body.innerHTML = '<button id="uiproof-focus-setter" type="button">Stop</button>';
      const stop = document.querySelector("#uiproof-focus-setter"), seen = [];
      stop.addEventListener("blur", () => seen.push("blur"));
      stop.addEventListener("focusout", () => seen.push("focusout"));
      stop.focus(); const before = document.activeElement === stop;
      stop.disabled = true;
      return [before, document.activeElement === stop, stop.disabled, [...seen]];
    });
    if (JSON.stringify(setter) !== JSON.stringify([true,true,true,[]])) broken.push({name: "native focused button retains focus through synchronous disable", got: JSON.stringify(setter)});
    // Observe one actual Enter activation. Focus can blur after keyup; the
    // source contract deliberately refuses those later focus observations.
    await page.evaluate(() => {
      document.body.innerHTML = '<button id="uiproof-focus-stop" type="button">Stop</button>';
      const stop = document.querySelector("#uiproof-focus-stop");
      window.__uiproofFocusedDisable = [];
      const active = () => document.activeElement === stop;
      for (const kind of ["keydown","keypress","click","blur","focusout","keyup"]) stop.addEventListener(kind, (event) => window.__uiproofFocusedDisable.push([event.type,active(),stop.disabled]));
      stop.addEventListener("click", () => { stop.disabled = true; });
    });
    await page.locator("#uiproof-focus-stop").focus();
    await page.keyboard.press("Enter");
    const actual = await page.evaluate(() => {
      const stop = document.querySelector("#uiproof-focus-stop");
      return [document.activeElement === stop, stop.disabled, window.__uiproofFocusedDisable];
    });
    // The portable activation contract is one ordered keydown/keypress/click
    // and a disabled control afterwards. Focus and target keyup timing differ
    // by engine, so record the full actual trace without claiming it portable.
    // The original strict timing observation below remains an independent
    // gate; its Firefox failure is not converted into a pass.
    const activation = [["keydown",true,false],["keypress",true,false],["click",true,false]];
    const activationEvents = actual[2].filter(([kind]) => ["keydown","keypress","click"].includes(kind));
    const commonActivation = actual[1] === true && JSON.stringify(activationEvents) === JSON.stringify(activation);
    observe("enterActivation", {commonActivation, actual});
    if (!commonActivation) broken.push({name: "one real Enter activates and disables the native button exactly once", got: JSON.stringify(actual)});
    const prefix = [["keydown",true,false],["keypress",true,false],["click",true,false],["keyup",true,true]];
    const suffix = actual[2].slice(prefix.length);
    const later = actual[0] ? suffix.length === 0 : JSON.stringify(suffix) === JSON.stringify([["blur",false,true],["focusout",false,true]]);
    if (!actual[1] || JSON.stringify(actual[2].slice(0,prefix.length)) !== JSON.stringify(prefix) || !later) broken.push({name: "one real Enter disables its native button with focus retained through keyup", got: JSON.stringify(actual)});
    // Individually required empty native controls must still prevent submit;
    // optional compatibility above does not turn validation off.
    const required = await page.evaluate(() => {
      const result = [];
      for (const field of ['<input type="datetime-local" required>', '<input type="file" accept="image/*" multiple required hidden>']) {
        const root = document.createElement("div");
        document.body.replaceChildren(root);
        root.innerHTML = '<form>' + field + '<button>Save</button></form>';
        const form = root.querySelector("form"), button = root.querySelector("button"), seen = [];
        button.addEventListener("click", () => seen.push("click"));
        form.addEventListener("submit", (event) => { event.preventDefault(); seen.push("submit"); });
        button.click();
        result.push(seen);
      }
      return result;
    });
    if (JSON.stringify(required) !== JSON.stringify([["click"],["click"]])) broken.push({name: "required empty datetime-local and multiple file each prevent submit", got: JSON.stringify(required)});
    return broken;
  } finally {
    await context.close();
  }
}
