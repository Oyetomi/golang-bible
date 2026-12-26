import { parseDocument } from "yaml";

/** The book uses YAML frontmatter only. Never evaluate a JavaScript engine. */
export default function frontmatter(source) {
  const match = /^\uFEFF?---[ \t]*\r?\n([\s\S]*?)\r?\n(?:---|\.\.\.)[ \t]*(?:\r?\n|$)/.exec(source);
  if (!match) return { data: {}, content: source };
  const document = parseDocument(match[1]);
  if (document.errors.length || document.warnings.length) throw document.errors[0] ?? document.warnings[0];
  const data = document.toJS({ maxAliasCount: 20 }) ?? {};
  if (typeof data !== "object" || Array.isArray(data)) throw new Error("Chapter frontmatter must be a YAML mapping");
  return { data, content: source.slice(match[0].length) };
}
