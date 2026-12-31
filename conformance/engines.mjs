import {existsSync, readFileSync} from "node:fs";
import path from "node:path";

export const ENGINES = ["chromium", "firefox", "webkit"];

// installed returns where Playwright expects this exact engine revision, and
// whether it is there. No other revision or system browser is ever used.
export function installed(playwright, name) {
  let file = playwright[name].executablePath();
  if (name === "chromium") {
    // Headless Chromium is a separate engine, which executablePath() does not name.
    const {revision} = JSON.parse(readFileSync(path.join(import.meta.dirname, "node_modules/playwright-core/browsers.json"), "utf8")).browsers.find((b) => b.name === "chromium-headless-shell");
    file = path.join(file.slice(0, file.indexOf(`${path.sep}chromium-`)), `chromium_headless_shell-${revision}`);
  }
  return {file, present: existsSync(file)};
}
