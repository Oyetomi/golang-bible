import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";

/**
 * Remembers what was read out of each chapter, in .cache/. Parsing all the
 * chapters takes several seconds, and without this every start of the site,
 * every code change under `pnpm dev` and every build worker did it again.
 *
 * An entry holds only for exactly the same chapter text, and for the same code
 * that read it: `code` lists the files that decide what an entry looks like.
 * Without a writable .cache/ everything still works, only slower.
 *
 * @template T
 * @param {string} name     the file in .cache/
 * @param {string[]} code   paths from the project folder
 */
export function chapterCache(name, code) {
  const root = process.cwd();
  const file = path.join(root, ".cache", `${name}.json`);
  const hash = (/** @type {string} */ text) => createHash("sha256").update(text).digest("base64url");
  /** @type {{ version: string, entries: Record<string, { hash: string, value: T }> } | undefined} */
  let saved;
  let changed = false;

  const load = () => {
    if (saved) return saved;
    let version = "";
    try {
      version = hash(["package.json", "lib/chapter-cache.mjs", ...code].map((f) => fs.readFileSync(path.join(root, f), "utf8")).join("\0"));
      const old = JSON.parse(fs.readFileSync(file, "utf8"));
      if (old.version === version) return (saved = /** @type {NonNullable<typeof saved>} */ (old));
    } catch {}
    return (saved = { version, entries: {} });
  };

  return {
    /** @param {string} key @param {string} source @param {() => T} read @returns {T} */
    get(key, source, read) {
      const { entries } = load();
      const now = hash(source);
      if (entries[key]?.hash !== now) {
        entries[key] = { hash: now, value: read() };
        changed = true;
      }
      return entries[key].value;
    },
    /** Call it after reading all the chapters. */
    save() {
      const store = load();
      if (!changed || !store.version) return;
      changed = false;
      try {
        fs.mkdirSync(path.dirname(file), { recursive: true });
        // Several build workers may save at once, so nobody sees half a file.
        const part = `${file}.${process.pid}`;
        fs.writeFileSync(part, JSON.stringify(store));
        fs.renameSync(part, file);
      } catch {}
    },
  };
}
