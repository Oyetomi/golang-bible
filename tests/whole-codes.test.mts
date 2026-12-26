import assert from "node:assert/strict";
import test from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import * as runtime from "react/jsx-runtime";
import { evaluate } from "@mdx-js/mdx";
import remarkGfm from "remark-gfm";
import { rehypeWholeCodes } from "../lib/mdx-whole-codes.mjs";

async function html(source: string) {
  const { default: Content } = await evaluate(source, {
    ...(runtime as any),
    remarkPlugins: [remarkGfm],
    rehypePlugins: [rehypeWholeCodes],
  });
  return renderToStaticMarkup(createElement(Content));
}

const table = (cell: string) => `| Code |\n|---|\n| ${cell} |\n`;

test("a short code in a table cell stays on one line", async () => {
  assert.match(await html(table("D-17")), /<td class="gb-nowrap">D-17<\/td>/);
  assert.match(await html(table("Send `no-store` always")), /<code class="gb-nowrap">no-store<\/code>/);
  assert.match(
    await html(table("Both M-10 and **M-19** agreed")),
    /<td>Both <span class="gb-nowrap">M-10<\/span> and <strong><span class="gb-nowrap">M-19<\/span><\/strong> agreed<\/td>/,
  );
});

test("longer words and text outside tables may still break", async () => {
  assert.doesNotMatch(await html(table("a well-understood-rule")), /gb-nowrap/);
  assert.doesNotMatch(await html("Dispute D-17 is outside a table."), /gb-nowrap/);
});
