import {Queue} from "../explore.mjs";
import {create} from "../primitives.mjs";

export const file = "examples/dialog/app.js";
export const subject = ["mountDetails"];
export const boundaries = [
  "Production mountDetails creates the buttons and details panel. The primitive contract observes their connected nodes, hidden property and text, not pixels or CSS layout.",
  "The host starts with one empty root and supplies the document primitive. HTML parser/bootstrap, physical pointing and focus are not exercised.",
  "Every order of up to four presses: either item at each step, or Close while the details are open. The panel is nonmodal.",
];
const first = "Blue kite has its own name and size", second = "Green bench has its own name and size", closed = "Close hides the panel", switched = "Selecting while open changes the panel";
export const cases = [{name: "Details buttons open their own content", reach: [first, second, closed, switched]}];
export const mutants = [
  {name: "missing-button", edits: [["    root.append(button);", "    if (item.id !== \"beta\") root.append(button);"]]},
  {name: "wrong-title", edits: [["      name.textContent = item.name;", "      name.textContent = items[0].name;"]]},
  {name: "field-outside-dialog", edits: [["  panel.append(name, size, close);", "  panel.append(name, close); root.append(size);"]]},
  {name: "field-hidden", edits: [["  size.id = \"detail-size\";", "  size.id = \"detail-size\"; size.hidden = true;"]]},
  {name: "wrong-size", edits: [["      size.textContent = item.size;", "      size.textContent = items[0].size;"]]},
  {name: "not-opened", edits: [["      panel.hidden = false;", "      panel.hidden = true;"]]},
  {name: "does-not-close", edits: [["close.onclick = () => { panel.hidden = true; };", "close.onclick = () => {};"]]},
];
export function world(program, _setup, reached) {
  const queue = new Queue(), host = create((why) => program.refuse(why)), root = host.root();
  program.enter({document: host.document});
  program.resolve("mountDetails")(root);
  const byID = (id) => host.document.getElementById(id);
  const expected = [["alpha", "Blue kite", "Small"], ["beta", "Green bench", "Large"]];
  let selection = null, presses = 0;
  const show = (item) => { const previous = selection; selection = item; presses++; host.dispatch(byID("open-" + item[0]), "click"); if (previous && previous !== item) reached(switched); };
  return {
    queue, refused: () => program.refused, before() {},
    mark: () => JSON.stringify([byID("details")?.hidden, byID("detail-name")?.textContent, byID("detail-size")?.textContent]),
    presses: () => presses < 4 ? [
      ...expected.map((item) => ({label: "press Details: " + item[1], run: () => show(item)})),
      ...selection ? [{label: "press Close", run() { selection = null; presses++; host.dispatch(byID("close-details"), "click"); }}] : [],
    ] : [],
    check(event) {
      for (const [id, name] of expected) {
        const button = byID("open-" + id);
        if (!button || !button.isConnected || button.parentNode !== root || button.hidden || button.disabled || button.textContent !== "Details: " + name) return "a Details button is missing or not available";
      }
      const panel = byID("details"), close = byID("close-details");
      if (!panel?.isConnected || panel.parentNode !== root || panel.getAttribute("role") !== "dialog" || panel.getAttribute("aria-labelledby") !== "detail-name" || !close?.isConnected || close.parentNode !== panel || close.disabled || close.hidden || close.textContent !== "Close") return "details panel or close control missing";
      if (!selection) {
        if (!panel.hidden) return "the details panel is not closed";
        if (event) reached(closed);
        return "";
      }
      if (panel.hidden) return "the selected details did not open";
      const name = byID("detail-name"), size = byID("detail-size");
      if (!name?.isConnected || !size?.isConnected || name.parentNode !== panel || size.parentNode !== panel || name.hidden || size.hidden) return "the dialog fields are missing or not visible within it";
      if (name.textContent !== selection[1]) return "the dialog shows the wrong title";
      if (size.textContent !== selection[2]) return "the dialog shows the wrong size";
      reached(selection[0] === "alpha" ? first : second);
      return "";
    },
  };
}
