import assert from "node:assert/strict";
import { test } from "node:test";
import fs from "node:fs";
import { compile } from "@mdx-js/mdx";
import rehypeSlug from "rehype-slug";
import remarkGfm from "remark-gfm";
import frontmatter from "../lib/frontmatter.mjs";
import { bestDefinition, entryHtml, letterOf, mergeDefinitions, readAllDefinitions, readDefinitions } from "../lib/glossary.mjs";
import { DIFFERENT_MEANINGS, LEFT_OUT, SAME_TERM } from "../lib/glossary-review.mjs";
import * as filterModule from "../lib/glossary-filter";

const { findRows } = ((filterModule as any).default ?? filterModule) as typeof filterModule;
const manifest = JSON.parse(fs.readFileSync("content/_manifest.json", "utf8"));
const definitions = readAllDefinitions(manifest);
// From the same reading: a chapter saved between two readings would make them differ.
const glossary = mergeDefinitions(definitions);

const chapter = (slug: string) => ({ slug, title: `About ${slug}`, path: `part-1/${slug}.mdx`, href: `/part-1/${slug}` });
const read = (source: string, slug = "one") => readDefinitions(source, chapter(slug));
const define = (term: string, text: string, slug: string) => read(`<Define term="${term}">\n${text}\n</Define>`, slug);

test("every definition in the chapters is in the glossary, or left out for a reason", () => {
  const listed = glossary.flatMap((entry) => entry.meanings.flatMap(({ shown, also }) => [shown, ...also]));
  const missing = definitions.filter((definition) => !listed.includes(definition));
  assert.ok(definitions.length > 900);
  assert.deepEqual(missing.map(({ term }) => term).sort(), [...LEFT_OUT.keys()].sort());
  assert.equal(new Set(glossary.map((entry) => entry.id)).size, glossary.length, "every entry has its own id");
});

test("the reviewed decisions still match the chapters", () => {
  const terms = new Set(definitions.map(({ term }) => term));
  for (const [main, ...others] of SAME_TERM) {
    for (const other of others) assert.ok(terms.has(other), `no chapter defines "${other}" any more`);
    assert.equal(glossary.filter((entry) => entry.name === main).length, 1, main);
  }
  for (const [term, meanings] of Object.entries(DIFFERENT_MEANINGS)) {
    const entry = glossary.find(({ name }) => name.toLowerCase() === term.toLowerCase());
    assert.equal(entry?.meanings.length, meanings.length + 1, term);
    for (const slug of meanings.flat()) {
      assert.ok(entry?.meanings.slice(1).some(({ shown, also }) => [shown, ...also].some((definition) => definition.chapter.slug === slug)), `${term}: ${slug}`);
    }
  }
});

test("links go to anchors that the chapter pages have", async () => {
  // Chapters with repeated headings, code in headings and definitions inside components.
  for (const slug of ["context-package", "http-servers", "in-process-event-bus", "oauth-oidc-from-the-ground-up"]) {
    const from = manifest.find((other: { slug: string }) => other.slug === slug);
    const ids = new Set<string>();
    const collect = () => (tree: any) => {
      const visit = (node: any) => { if (node.properties?.id) ids.add(node.properties.id); node.children?.forEach(visit); };
      visit(tree);
    };
    await compile(frontmatter(fs.readFileSync(`content/${from.path}`, "utf8")).content, { remarkPlugins: [remarkGfm], rehypePlugins: [rehypeSlug, collect] });
    const links = definitions.filter((definition) => definition.chapter.slug === slug).map(({ href }) => href.split("#")[1]);
    assert.ok(links.length > 0 && ids.size > 0, slug);
    for (const anchor of links) if (anchor) assert.ok(ids.has(anchor), `${from.href}#${anchor}`);
  }
});

test("a definition becomes HTML with every piece of text escaped", () => {
  const [one] = read('---\ntitle: T\n---\n## The `Heap` & more\n\n<Define term="`heap`">\n**Big** *old* `a < b && c` \\<script> [here](#top) [there](/part-1/two)\n\n- one\n- two\n</Define>');
  assert.equal(one.term, "heap");
  assert.equal(one.line, 6);
  assert.equal(one.href, "/part-1/one#the-heap--more");
  assert.equal(one.html, "<p><strong>Big</strong> <em>old</em> <code>a &lt; b &amp;&amp; c</code> &lt;script&gt; "
    + '<a href="/part-1/one#top">here</a> <a href="/part-1/two">there</a></p><ul><li>one</li><li>two</li></ul>');
  const [inline] = read('<Define term="x">one line</Define>');
  assert.equal(inline.html, "<p>one line</p>");
  assert.match(entryHtml(mergeDefinitions(define("a &lt; b", "text", "one"))[0]), /<dt>a &lt; b<\/dt>/);
});

test("a definition that can't be shown plainly stops the build and names the file and line", () => {
  for (const [inside, reason] of [
    ["see <Chip>this</Chip>", "<Chip>"],
    ["there are {1 + 1} of them", "mdxTextExpression"],
    ["[run](javascript:alert)", 'a link to "javascript:alert"'],
    ["[elsewhere](//example.com)", 'a link to "//example.com"'],
    ["| a |\n| --- |\n| b |", "table"],
    ["", "no text"],
  ]) {
    assert.throws(() => read(`Intro.\n\n<Define term="x">\n${inside}\n</Define>`), (error: Error) =>
      error.message.startsWith("content/part-1/one.mdx:3:") && error.message.includes(reason), inside);
  }
  assert.throws(() => read("<Define term={name}>\ntext\n</Define>"), /one\.mdx:1:.*isn't plain text/);
});

test("spellings of one term are merged, and brackets that change the meaning are not", () => {
  const names = (...terms: string[]) => mergeDefinitions(terms.flatMap((term, i) => define(term, `Text number ${i}.`, `c${i}`))).map((entry) => entry.name);
  assert.deepEqual(names("Split-brain", "split brain", "Split brains"), ["Split-brain"]);
  assert.deepEqual(names("TTL", "TTL (time to live)", "TTL (time-to-live)", "Time to live"), ["TTL (time to live)"]);
  assert.deepEqual(names("CRD (CustomResourceDefinition)", "Custom Resource Definition (CRD)"), ["CRD (CustomResourceDefinition)"]);
  assert.deepEqual(names("PKCE — Proof Key for Code Exchange", "PKCE"), ["PKCE — Proof Key for Code Exchange"]);
  assert.deepEqual(names("Stack", "Stack (memory)"), ["Stack", "Stack (memory)"]);
  assert.deepEqual(names("DNS", "bus", "class"), ["bus", "class", "DNS"]);
});

test("the earliest definition is shown unless it is less than half as long as another", () => {
  const long = "A much longer explanation of the very same idea, with a reason and an example.";
  const at = (first: string, second: string) => bestDefinition([...define("x", first, "one"), ...define("x", second, "two")]).chapter.slug;
  assert.equal(at("Too short.", long), "two");
  assert.equal(at("An explanation of the idea, with a reason.", long), "one");
  assert.equal(at(long, "Too short."), "one");
});

test("meanings that differ stay apart and name their chapters", () => {
  const receiver = glossary.find((entry) => entry.name === "Receiver");
  assert.ok(receiver);
  const html = entryHtml(receiver);
  assert.equal(html.match(/<dd>/g)?.length, 2);
  assert.match(html, /Meaning 1 of 2[\s\S]*\/track-redis\/redis-store#[\s\S]*Meaning 2 of 2[\s\S]*\/appendix\/opentelemetry-collector-custom-processors#/);
});

test("entries are in order, under a letter that fits", () => {
  const letters = glossary.map(letterOf);
  assert.deepEqual(letters, [...letters].sort());
  assert.equal(letterOf(glossary.find((entry) => entry.name === "//go:embed")!), "G");
  assert.equal(letterOf(glossary.find((entry) => entry.name === "The heap property")!), "H");
});

test("the filter looks at names first, then inside definitions", () => {
  const rows = [
    { name: "Back-pressure", text: "Back-pressure slow down" },
    { name: "Mutex", text: "Mutex a lock" },
    { name: "TTL (time to live)", text: "TTL how long a lock or key lives" },
  ];
  assert.equal(findRows(rows, "  "), null);
  assert.deepEqual(findRows(rows, "MUT"), { rows: [1], by: "name" });
  assert.deepEqual(findRows(rows, "back pressure"), { rows: [0], by: "name" });
  assert.deepEqual(findRows(rows, "backpressure"), { rows: [0], by: "name" });
  assert.deepEqual(findRows(rows, "live time"), { rows: [2], by: "name" });
  assert.deepEqual(findRows(rows, "lock"), { rows: [1, 2], by: "text" });
  assert.deepEqual(findRows(rows, "zzz"), { rows: [], by: "text" });
  assert.deepEqual(findRows(rows, "-"), { rows: [0], by: "name" });
});
