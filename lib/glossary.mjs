import fs from "node:fs";
import path from "node:path";
import { createProcessor } from "@mdx-js/mdx";
import GithubSlugger from "github-slugger";
import remarkGfm from "remark-gfm";
import { chapterCache } from "./chapter-cache.mjs";
import { literalProp } from "./course-facts.mjs";
import matter from "./frontmatter.mjs";
import { DIFFERENT_MEANINGS, LEFT_OUT, SAME_TERM } from "./glossary-review.mjs";

/**
 * The glossary, built from the <Define> entries in the chapters. The page and
 * the search index both call buildGlossary; lib/glossary-review.mjs holds the
 * decisions that need a person: which names mean the same, and which don't.
 *
 * @typedef {{ slug: string, title: string, path: string, href: string }} Chapter
 *
 * @typedef {object} Definition   one <Define> in one chapter
 * @property {string} term
 * @property {string} html        the definition, ready for the page
 * @property {string} text        the same without markup
 * @property {Chapter} chapter
 * @property {number} line        line in the chapter file
 * @property {string} href        the chapter, at the heading above the definition
 *
 * @typedef {object} Entry        one term in the glossary
 * @property {string} id
 * @property {string} name
 * @property {string[]} aliases   other ways the chapters write it
 * @property {{ shown: Definition, also: Definition[] }[]} meanings
 */

const processor = createProcessor({ remarkPlugins: [remarkGfm] });

/** @param {string} value */
export const escapeHtml = (value) => value.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c] ?? c);

/** The text of a node, as rehype-slug reads it. @param {any} node @returns {string} */
const plain = (node) => node.value !== undefined ? (/^mdx/.test(node.type) ? "" : node.value)
  : (node.children ?? []).map(plain).join("");

/**
 * Turns the Markdown inside a <Define> into HTML. It knows the few kinds of
 * Markdown that definitions use and escapes every piece of text. Anything else,
 * such as a component or a {expression}, stops the build: a reader must never
 * see raw MDX, and must never miss half a definition without anyone noticing.
 *
 * @param {any} node
 * @param {string} chapterHref
 * @returns {string}
 */
export function definitionHtml(node, chapterHref) {
  const inside = () => node.children.map((/** @type {any} */ child) => definitionHtml(child, chapterHref)).join("");
  switch (node.type) {
    case "text": return escapeHtml(node.value);
    case "inlineCode": return `<code>${escapeHtml(node.value)}</code>`;
    case "strong": return `<strong>${inside()}</strong>`;
    case "emphasis": return `<em>${inside()}</em>`;
    case "break": return "<br>";
    case "paragraph": return `<p>${inside()}</p>`;
    case "list": return node.ordered ? `<ol>${inside()}</ol>` : `<ul>${inside()}</ul>`;
    // A list without blank lines has no paragraphs around its items.
    case "listItem": return `<li>${inside().replace(/^<p>([\s\S]*?)<\/p>/, "$1")}</li>`;
    case "code": return `<pre class="model-code"><code>${escapeHtml(node.value)}</code></pre>`;
    case "link": {
      const href = node.url.startsWith("#") ? chapterHref + node.url : node.url;
      if (!/^(\/(?!\/)|https:\/\/)/.test(href)) throw new Error(`a link to "${node.url}"`);
      return `<a href="${escapeHtml(href)}">${inside()}</a>`;
    }
    default: throw new Error(node.name ? `<${node.name}>` : node.type);
  }
}

/**
 * Every <Define> in one chapter, in the order a reader meets them.
 *
 * @param {string} source
 * @param {Chapter} chapter
 * @returns {Definition[]}
 */
export function readDefinitions(source, chapter) {
  /** @type {Definition[]} */
  const found = [];
  const body = matter(source).content;
  const linesAbove = source.slice(0, source.length - body.length).split("\n").length - 1;
  const slugger = new GithubSlugger();
  let anchor = "";
  const visit = (/** @type {any} */ node) => {
    // <Define> has no anchor of its own, so a link goes to the heading above it.
    if (node.type === "heading") anchor = "#" + slugger.slug(plain(node));
    if (node.name !== "Define") return node.children?.forEach(visit);
    const line = node.position.start.line + linesAbove;
    try {
      const term = literalProp(node, "term")?.replace(/`/g, "").replace(/\s+/g, " ").trim();
      if (!term) throw new Error("a term that isn't plain text");
      // One line of <Define>…</Define> has its text directly inside, without a paragraph.
      const inline = node.type === "mdxJsxTextElement";
      const html = node.children.map((/** @type {any} */ child) => definitionHtml(child, chapter.href)).join("").trim();
      const text = node.children.map(plain).join(" ").replace(/\s+/g, " ").trim();
      if (!text) throw new Error("no text");
      found.push({ term, html: inline ? `<p>${html}</p>` : html, text, chapter, line, href: chapter.href + anchor });
    } catch (error) {
      throw new Error(`content/${chapter.path}:${line}: the glossary can't show this <Define>: it has ${error instanceof Error ? error.message : error}`);
    }
  };
  visit(processor.parse(body));
  return found;
}

/** "Split-brain", "split brain" and "Split brains" are one term. @param {string} name */
const fold = (name) => {
  const words = name.replace(/^the /i, "").split(/[\s-]+/);
  const last = words[words.length - 1];
  if (/[a-z]{3}s$/.test(last) && !/(ss|us|is)$/.test(last)) words[words.length - 1] = last.slice(0, -1);
  return words.join("").toLowerCase();
};

/** Is `short` made of the first letters of `long`, with or without its small words? @param {string} short @param {string} long */
function abbreviates(short, long) {
  if (!/^[A-Za-z0-9]{2,8}$/.test(short)) return false;
  const words = long.replace(/([a-z])([A-Z])/g, "$1 $2").split(/[\s/-]+/);
  const letters = (/** @type {string[]} */ list) => list.map((word) => word[0]).join("").toLowerCase();
  return [words, words.filter((word) => !/^(for|of|and|the)$/.test(word))].some((list) => letters(list) === short.toLowerCase());
}

/**
 * "TTL (time to live)" and "Dead-letter queue (DLQ)" each hold a short and a
 * long name for one thing. Other brackets, as in "Transaction (ledger)", may
 * tell two meanings apart, so those stay part of the name.
 *
 * @param {string} term
 * @returns {{ short: string, long: string } | null}
 */
function bothNames(term) {
  const [, first, bracket, dash] = term.match(/^(.+?) (?:\((.+)\)|[—–] (.+))$/) ?? [];
  const second = bracket ?? dash;
  if (!second) return null;
  if (abbreviates(first, second)) return { short: first, long: second };
  if (abbreviates(second, first)) return { short: second, long: first };
  return null;
}

/** "Benchmark (testing.B)" without its brackets, "OAuth 2.0 — delegated authorization" without its tail. @param {string} name */
const base = (name) => name.replace(/ [—–] .*$/, "").replace(/ \(.*\)$/, "");

/**
 * Which definition a reader sees when several chapters define a term: the
 * earliest in reading order, because it was written for the reader who knows
 * least. When it is less than half as long as the longest one, it is only a
 * reminder, and the earliest one that is at least that long is shown instead.
 *
 * @param {Definition[]} definitions  in reading order
 */
export function bestDefinition(definitions) {
  const enough = Math.max(...definitions.map((definition) => definition.text.length)) / 2;
  return /** @type {Definition} */ (definitions.find((definition) => definition.text.length >= enough));
}

/**
 * @param {Definition[]} definitions  in reading order
 * @returns {Entry[]}  A to Z
 */
export function mergeDefinitions(definitions) {
  /** @type {Map<string, string>} short name → long name */
  const longNames = new Map();
  for (const { term } of definitions) {
    const names = bothNames(term);
    if (names) longNames.set(fold(names.short), fold(names.long));
  }
  const reviewed = new Map(SAME_TERM.flatMap(([main, ...others]) => others.map((other) => [fold(other), fold(bothNames(main)?.long ?? main)])));
  const keyOf = (/** @type {string} */ term) => {
    const names = bothNames(term);
    const key = reviewed.get(fold(term)) ?? fold(names?.long ?? term);
    return longNames.get(key) ?? key;
  };

  /** @type {Map<string, Definition[]>} */
  const groups = new Map();
  for (const definition of definitions) {
    if (LEFT_OUT.has(definition.term)) continue;
    const key = keyOf(definition.term);
    groups.set(key, [...(groups.get(key) ?? []), definition]);
  }

  const slugger = new GithubSlugger();
  const chosen = new Map(SAME_TERM.map(([main]) => [keyOf(main), main]));
  const split = new Map(Object.entries(DIFFERENT_MEANINGS).map(([term, meanings]) => [keyOf(term), meanings]));
  return [...groups].map(([key, group]) => {
    const others = split.get(key) ?? [];
    const meanings = [
      group.filter((definition) => !others.flat().includes(definition.chapter.slug)),
      ...others.map((slugs) => group.filter((definition) => slugs.includes(definition.chapter.slug))),
    ].filter((meaning) => meaning.length > 0).map((meaning) => {
      const shown = bestDefinition(meaning);
      return { shown, also: meaning.filter((definition) => definition !== shown) };
    });
    const names = [...new Set(group.map((definition) => definition.term))];
    // Without a chosen name, the one that spells out its abbreviation says the
    // most. Then comes the name of the shown definition, with a capital letter
    // if any chapter uses one.
    const own = names.find(bothNames) ?? meanings[0].shown.term;
    const name = chosen.get(key) ?? names.find((other) => fold(other) === fold(own) && /^[A-Z]/.test(other)) ?? own;
    // Only a name that a reader could look for in another place is worth showing.
    const said = new Set([name, base(name), name.match(/ \((.*)\)$/)?.[1] ?? "", bothNames(name)?.long ?? ""].map(fold));
    const aliases = names.filter((other) => !said.has(fold(base(other))) && said.add(fold(base(other))));
    return { id: "", name, aliases, meanings };
  }).sort((a, b) => sortName(a.name).localeCompare(sortName(b.name), "en"))
    .map((entry) => ({ ...entry, id: "term-" + slugger.slug(entry.name.replace(/[^\p{L}\p{N}]+/gu, " ").trim()) }));
}

/**
 * One entry as HTML for the page: a <dt>, then a <dd> for each meaning with
 * links to every chapter that defines it.
 *
 * @param {Entry} entry
 */
export function entryHtml(entry) {
  const link = (/** @type {Definition} */ { href, chapter }) => `<a href="${escapeHtml(href)}">${escapeHtml(chapter.title)}</a>`;
  const meanings = entry.meanings.map(({ shown, also }, i) => {
    // A chapter that defines the term twice is still one place to read.
    const chapters = new Set([shown.chapter.slug]);
    const others = also.filter(({ chapter }) => !chapters.has(chapter.slug) && chapters.add(chapter.slug));
    return "<dd>"
      + (entry.meanings.length > 1 ? `<p class="gls-sense">Meaning ${i + 1} of ${entry.meanings.length}</p>` : "")
      + shown.html
      + `<p class="gls-from">From ${link(shown)}${others.length ? `. Also in ${others.map(link).join(", ")}` : ""}.</p></dd>`;
  });
  const also = entry.aliases.length ? `<span class="gls-also">Also written: ${entry.aliases.map(escapeHtml).join("; ")}</span>` : "";
  return `<div class="gls-entry" id="${entry.id}"><dt>${escapeHtml(entry.name)}${also}</dt>${meanings.join("")}</div>`;
}

/** "//go:embed" sorts under G, and "The heap property" under H. @param {string} name */
const sortName = (name) => name.replace(/^the /i, "").replace(/^[^\p{L}\p{N}]+/u, "");

/** The letter an entry stands under. @param {Entry} entry */
export const letterOf = (entry) => /^[a-z]/i.test(sortName(entry.name)) ? sortName(entry.name)[0].toUpperCase() : "#";

/** @type {Map<string, { signature: string, definitions: Definition[] }>} */
const files = new Map();
const cache = /** @type {ReturnType<typeof chapterCache<Omit<Definition, "chapter">[]>>} */ (
  chapterCache("definitions", ["lib/glossary.mjs", "lib/course-facts.mjs", "lib/frontmatter.mjs"])
);
const BOOK = path.join(process.cwd(), "content");

/**
 * Reads the chapters in manifest order, which is reading order. A chapter that
 * isn't written yet is passed over. Files that didn't change aren't read again.
 *
 * @param {Chapter[]} chapters
 * @param {string} [content]
 */
export function readAllDefinitions(chapters, content = BOOK) {
  const all = chapters.flatMap((chapter) => {
    const file = path.join(content, chapter.path);
    const stat = fs.statSync(file, { throwIfNoEntry: false });
    if (!stat) return [];
    const signature = `${stat.mtimeMs}:${stat.size}`;
    let entry = files.get(file);
    if (entry?.signature !== signature) {
      const source = fs.readFileSync(file, "utf8");
      const read = () => readDefinitions(source, chapter);
      const definitions = content === BOOK
        ? cache.get(chapter.path + chapter.href, source, () => read().map(({ chapter: _, ...rest }) => rest)).map((rest) => ({ ...rest, chapter }))
        : read();
      entry = { signature, definitions };
      files.set(file, entry);
    }
    return entry.definitions;
  });
  if (content === BOOK) cache.save();
  return all;
}

/** @param {Chapter[]} chapters @param {string} [content] */
export const buildGlossary = (chapters, content) => mergeDefinitions(readAllDefinitions(chapters, content));
