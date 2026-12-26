/** Treat authored object keys as data, not references to JavaScript globals.
 * next-mdx-remote's additional JS filter otherwise mistakes {http: "HTTP"}
 * for access to the Node http module. Values and computed keys stay untouched.
 */
export function remarkLiteralDataKeys() {
  const normalize = (node) => {
    if (!node || typeof node !== "object") return;
    if (node.type === "Property" && !node.computed && node.key?.type === "Identifier") {
      node.key = { type: "Literal", value: node.key.name, raw: JSON.stringify(node.key.name) };
    }
    for (const [key, value] of Object.entries(node)) {
      if (key === "parent" || key === "position" || key === "loc") continue;
      if (Array.isArray(value)) value.forEach(normalize);
      else if (value && typeof value === "object") normalize(value);
    }
  };
  return (tree) => {
    const visit = (node) => {
      for (const attribute of node.attributes ?? []) normalize(attribute.value?.data?.estree);
      for (const child of node.children ?? []) visit(child);
    };
    visit(tree);
  };
}
