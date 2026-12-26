// The disputes system exists as runner steps in exercises/disputes. This builds
// the finished program from them, the way the runner does for a reader who uses
// every reference.
import fs from "node:fs";
import path from "node:path";

export const STEPS = "exercises/disputes";
export const SYSTEM = "modules/track-disputes";

/** What the module has on top of the system: programs that measure, and their output. */
export const EXTRA = /^(_measure\/|out\/|measure\.sh$|\.gitignore$)/;

/** @typedef {Map<string, string>} Files  a path with forward slashes, and the text */

/** @param {string} dir @returns {Files} */
export function readTree(dir) {
  /** @type {Files} */
  const files = new Map();
  if (!fs.existsSync(dir)) return files; // a step may have no starter/
  for (const entry of fs.readdirSync(dir, { recursive: true, encoding: "utf8" })) {
    const name = entry.split(path.sep).join("/");
    if (path.basename(name) === ".DS_Store" || !fs.statSync(path.join(dir, name)).isFile()) continue;
    files.set(name, fs.readFileSync(path.join(dir, name), "utf8"));
  }
  return files;
}

/** The step folders in order. @param {string} [steps] */
export function stepNames(steps = STEPS) {
  return fs.readdirSync(steps).filter((name) => /^\d+-/.test(name)).sort();
}

/**
 * Applies the steps in order. `through` stops after that chapter, and `only` leaves out the other steps.
 * @param {string} [steps] @param {{through?: number, only?: Set<string>}} [options] @returns {Files}
 */
export function finished(steps = STEPS, { through = Infinity, only } = {}) {
  /** @type {Files} */
  const files = new Map();
  for (const step of stepNames(steps)) {
    if (Number(step.slice(0, 2)) > through) break;
    if (only && !only.has(step)) continue;
    const at = path.join(steps, step);
    /** @type {{remove?: string[]}} */
    const { remove = [] } = JSON.parse(fs.readFileSync(path.join(at, "exercise.json"), "utf8"));
    for (const name of remove) files.delete(name);
    for (const [name, text] of readTree(path.join(at, "given"))) files.set(name, text);
    for (const [name, text] of readTree(path.join(at, "starter"))) if (!files.has(name)) files.set(name, text);
    for (const part of ["tests", "reference"]) {
      for (const [name, text] of readTree(path.join(at, part))) files.set(name, text);
    }
  }
  return files;
}

/** @param {string} dir @param {Files} files */
export function writeTree(dir, files) {
  for (const [name, text] of files) {
    fs.mkdirSync(path.dirname(path.join(dir, name)), { recursive: true });
    fs.writeFileSync(path.join(dir, name), text);
  }
}
