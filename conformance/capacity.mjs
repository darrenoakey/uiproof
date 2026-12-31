import {execFileSync} from "node:child_process";
import os from "node:os";

const BROWSERS = /ms-playwright|headless[-_]shell|MiniBrowser|cucumber-js/;

// busy says why this machine should not take the work now, or returns "". Above
// twice its processors the lane would compete, and its waits would measure the
// queue. Another automated browser run means the same.
export function busy() {
  const load = os.loadavg()[0], limit = 2 * os.cpus().length;
  if (load > limit) return `load ${load.toFixed(1)} is above ${limit}`;
  const other = execFileSync("ps", ["-Ao", "comm="], {encoding: "utf8"}).split("\n").find((line) => BROWSERS.test(line));
  return other ? `another automated browser is running: ${other.trim()}` : "";
}
