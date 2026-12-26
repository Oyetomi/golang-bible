import { createProcessor } from "@mdx-js/mdx";
import matter from "./frontmatter.mjs";
import { progressKey, BOUNTY_LAB_TITLES, RANGE_LAB_TITLES, rangeLabChapter } from "./progress-keys.mjs";

const parser = createProcessor();

/** Read literal MDX attributes without evaluating arbitrary chapter JavaScript. */
export function literalProp(node, name) {
  const attribute = node.attributes?.find((a) => a.type === "mdxJsxAttribute" && a.name === name);
  const value = attribute?.value;
  if (typeof value === "string") return value;
  const expression = value?.data?.estree?.body?.[0]?.expression;
  if (expression?.type === "Literal") return expression.value;
  if (expression?.type === "TemplateLiteral" && !expression.expressions.length) {
    return expression.quasis[0].value.cooked;
  }
  return undefined;
}

export function courseElements(source, names) {
  const found = [];
  const visit = (node) => {
    if (names.includes(node.name)) found.push(node);
    for (const child of node.children ?? []) visit(child);
  };
  visit(parser.parse(matter(source).content));
  return found;
}

export function extractTasks(slug, source) {
  return courseElements(source, ["QuickCheck", "PredictLab", "Lab", "Exercise", "BountyLab", "RangeLab", "HackLab"]).flatMap((node) => {
    // The in-page security range labs and HackLab record `<chapter>:<flag>`
    // directly into profile.solvedLabs — never through progressKey. Their task
    // id must equal the recorded chapter prefix exactly so taskSolved's
    // `id + ":"` prefix match credits captures already stored in profiles.
    if (node.name === "BountyLab" || node.name === "RangeLab") {
      const lab = literalProp(node, "lab");
      const title = (node.name === "BountyLab" ? BOUNTY_LAB_TITLES : RANGE_LAB_TITLES)[lab];
      if (typeof title !== "string") return [];
      return [{ id: rangeLabChapter(title), label: title, kind: "lab", points: 50 }];
    }
    if (node.name === "HackLab") {
      const title = literalProp(node, "title");
      if (typeof title !== "string") return [];
      return [{ id: title, label: title, kind: "lab", points: 50 }];
    }
    const kind = node.name === "Lab" ? "lab" : node.name === "Exercise" ? "exercise" : "check";
    const label = literalProp(node, node.name === "QuickCheck" ? "question" : node.name === "PredictLab" ? "prompt" : "title")
      ?? (node.name === "PredictLab" ? "What does this print?" : undefined);
    if (typeof label !== "string") return [];
    const code = node.name === "PredictLab" ? literalProp(node, "code") ?? "" : "";
    return [{
      id: progressKey(slug, kind, label, code), label, kind,
      points: kind === "lab" ? literalProp(node, "points") ?? 50 : kind === "exercise" ? 25 : 15,
      legacyKey: label,
    }];
  });
}
