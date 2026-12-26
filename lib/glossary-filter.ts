/* The filter behind the glossary's search box. The page already holds every
   entry as HTML, so this only decides which ones stay visible. */

export type Row = { name: string; text: string };

/** Which rows to show, and whether the words were in a name or in a definition. */
export type Found = { rows: number[]; by: "name" | "text" };

/** "Back pressure", "back-pressure" and "backpressure" are the same search. */
const squeeze = (value: string) => value.replace(/[\s-]+/g, "");

/**
 * Names come first. Only when no name has the words does the search look inside
 * the definitions: most common words appear in many of them, and a long list
 * would bury the term a reader is looking for.
 */
export function findRows(rows: Row[], query: string): Found | null {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return null;
  const pick = (matches: (row: Row) => boolean) => rows.flatMap((row, i) => (matches(row) ? [i] : []));
  const squeezed = squeeze(words.join(""));
  const named = pick(({ name }) => {
    const lower = name.toLowerCase();
    return words.every((word) => lower.includes(word)) || (squeezed !== "" && squeeze(lower).includes(squeezed));
  });
  if (named.length > 0) return { rows: named, by: "name" };
  return { rows: pick(({ text }) => words.every((word) => text.toLowerCase().includes(word))), by: "text" };
}
