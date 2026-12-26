/**
 * Keeps short codes such as "D-17" or "no-store" on one line in table cells.
 * On phones a browser breaks them at the hyphen.
 *
 * It runs while the chapter is compiled. Doing it in the page would change
 * the text before React has taken it over, and React then draws the whole
 * chapter a second time.
 */
const SHORT = /^[A-Za-z0-9._$€£]+-[A-Za-z0-9._]+$/;
const INSIDE = /\b[A-Za-z]{1,4}-\d{1,5}\b/g;
const LONGEST = 10;

const isCell = (node) => node.type === "element" && (node.tagName === "td" || node.tagName === "th");
const textOf = (node) => (node.type === "text" ? node.value : (node.children ?? []).map(textOf).join(""));
const isShort = (text) => text.length <= LONGEST && SHORT.test(text);

function keepWhole(node) {
  const before = node.properties?.className ?? [];
  node.properties = { ...node.properties, className: [...[before].flat(), "gb-nowrap"] };
}

function wrapCodes(node) {
  node.children = (node.children ?? []).flatMap((child) => {
    if (child.type === "element" && child.tagName === "code") {
      if (isShort(textOf(child).trim())) keepWhole(child);
      return [child];
    }
    if (child.type !== "text") {
      wrapCodes(child);
      return [child];
    }
    const parts = [];
    let from = 0;
    for (const match of child.value.matchAll(INSIDE)) {
      if (match.index > from) parts.push({ type: "text", value: child.value.slice(from, match.index) });
      parts.push({
        type: "element",
        tagName: "span",
        properties: { className: ["gb-nowrap"] },
        children: [{ type: "text", value: match[0] }],
      });
      from = match.index + match[0].length;
    }
    if (!parts.length) return [child];
    if (from < child.value.length) parts.push({ type: "text", value: child.value.slice(from) });
    return parts;
  });
}

export function rehypeWholeCodes() {
  return function visit(node) {
    if (isCell(node)) {
      if (isShort(textOf(node).trim())) keepWhole(node);
      else wrapCodes(node);
      return;
    }
    for (const child of node.children ?? []) visit(child);
  };
}
