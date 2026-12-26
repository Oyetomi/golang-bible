/** Give code inside component props its indentation back.
 *
 * The MDX parser removes up to one tab from the start of every line inside
 * {...}, also when that line is part of a template literal. So a Lab's
 * starter={`...`} or a BeforeAfter's bad={`...`} lost its first level of
 * indentation on the page. The parser does keep where each literal sits in the
 * file, so this plugin reads the text again from there.
 *
 * A literal is only replaced when the two texts differ in nothing but the
 * indentation. Anything else stays as the parser made it.
 */
const ESCAPES = { n: "\n", t: "\t", r: "\r", b: "\b", f: "\f", v: "\v", 0: "\0" };

/** The value of a template literal whose source text is `raw`. */
function cook(raw) {
  return raw.replace(/\r\n?/g, "\n").replace(
    /\\(?:u\{([0-9a-fA-F]+)\}|u([0-9a-fA-F]{4})|x([0-9a-fA-F]{2})|([\s\S]))/g,
    (_, point, unit, byte, char) => {
      if (point ?? unit ?? byte) return String.fromCodePoint(parseInt(point ?? unit ?? byte, 16));
      return char === "\n" ? "" : (ESCAPES[char] ?? char);
    },
  );
}

const withoutIndent = (text) => text.replace(/\r\n?/g, "\n").replace(/^[ \t]+/gm, "");

export function remarkKeepIndent() {
  return (tree, file) => {
    const source = String(file);
    const restore = (node) => {
      if (!node || typeof node !== "object") return;
      if (node.type === "TemplateElement" && node.value?.raw?.includes("\n")) {
        const raw = source.slice(node.start, node.end);
        if (raw !== node.value.raw && withoutIndent(raw) === withoutIndent(node.value.raw)) {
          node.value = { raw, cooked: cook(raw) };
        }
        return;
      }
      for (const [key, value] of Object.entries(node)) {
        if (key === "parent" || key === "position" || key === "loc") continue;
        if (Array.isArray(value)) value.forEach(restore);
        else if (value && typeof value === "object") restore(value);
      }
    };
    const visit = (node) => {
      for (const attribute of node.attributes ?? []) restore(attribute.value?.data?.estree);
      for (const child of node.children ?? []) visit(child);
    };
    visit(tree);
  };
}
