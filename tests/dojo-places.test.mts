import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { DOJO_PLACES, rehypeDojoCards } from "../lib/dojo-places.mjs";
import { readTracks } from "../lib/practice.mjs";

const offered = /deskTracks = \[\]string\{([^}]*)\}/.exec(fs.readFileSync("tools/dojo/web.go", "utf8"))![1].match(/[a-z-]+/g)!;
const exercises = readTracks().tracks.filter((t) => offered.includes(t.id)).flatMap((t) => t.exercises.map((e) => ({ id: `${t.id}/${e.slug}`, lesson: e.lesson })));

test("every exercise that dojo offers in the browser has one place in its own chapter", () => {
  const placed = Object.entries(DOJO_PLACES).flatMap(([file, steps]) => steps.flatMap((s) => s.exercises.map((e) => ({ id: e.id, file }))));
  assert.deepEqual(placed.map((p) => p.id).sort(), exercises.map((e) => e.id).sort());
  for (const { id, file } of placed) {
    const lesson = exercises.find((e) => e.id === id)!.lesson.split("#")[0];
    assert.equal(file.replace(/\/\d+-/, "/").replace(/\.mdx$/, ""), lesson.slice(1), id);
    assert.ok(fs.existsSync(path.join("content", file)));
  }
});

test("the steps are in the chapter, in the order in which they are listed", () => {
  for (const [file, steps] of Object.entries(DOJO_PLACES)) {
    const text = fs.readFileSync(path.join("content", file), "utf8").replace(/^```[\s\S]*?^```/gm, "");
    // The same rule as rehype-slug, for the headings that this book has.
    const slugs = [...text.matchAll(/^#{2,3} (.+)$/gm)].map((m) => m[1].toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, "").replace(/ /g, "-"));
    const at = steps.map((s) => slugs.indexOf(s.after));
    assert.ok(!at.includes(-1), `${file}: no step ${steps[at.indexOf(-1)]?.after}`);
    assert.deepEqual(at, [...at].sort((a, b) => a - b), file);
  }
});

test("a card stands at the end of its step, and a step that is gone stops the build", () => {
  const file = "part-1/01-go-fundamentals.mdx";
  const h = (id: string) => ({ type: "element", tagName: "h3", properties: { id }, children: [] });
  const p = { type: "element", tagName: "p", properties: {}, children: [] };
  const tree = { children: DOJO_PLACES[file].flatMap((s) => [h(s.after), p]) as { type: string; name?: string }[] };
  rehypeDojoCards({ path: file })(tree);
  assert.deepEqual(tree.children.slice(0, 5).map((n) => n.name ?? n.type), ["element", "element", "DojoCard", "DojoCard", "element"]);
  const ruled = { children: [...DOJO_PLACES[file].flatMap((s) => [h(s.after), p]), { type: "element", tagName: "hr", children: [] }, { type: "mdxJsxFlowElement", name: "MentalModel", children: [] }] as { type: string; name?: string; tagName?: string }[] };
  rehypeDojoCards({ path: file })(ruled);
  assert.deepEqual(ruled.children.slice(-3).map((n) => n.name ?? n.tagName), ["DojoCard", "hr", "MentalModel"]);
  assert.throws(() => rehypeDojoCards({ path: file })({ children: [] }), /has no step/);
});
