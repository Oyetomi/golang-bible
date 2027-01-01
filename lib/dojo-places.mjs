// Where a chapter offers which exercise. A card appears at the end of the step
// named by `after`, so the reader has just learned what the exercise needs.
// `note` explains, in a sentence, whatever the chapter hasn't taught by then.
import { readTracks } from "./practice.mjs";

/** @typedef {{ id: string, note?: string }} Place */
/** @type {Record<string, { after: string, exercises: Place[] }[]>} */
export const DOJO_PLACES = {
  "part-1/01-go-fundamentals.mdx": [
    { after: "step-1-four-ways-to-make-a-variable-one-habit", exercises: [
      { id: "basics/01-welcome", note: "The function around the gap is there already: name holds the customer's name, and return hands back the text after it. A + joins two texts." },
      { id: "basics/02-give-it-a-name" },
    ] },
    { after: "step-2-a-block-can-hide-another-variable", exercises: [{ id: "basics/07-two-variables-one-name" }] },
    { after: "step-1-if", exercises: [
      { id: "basics/05-not-filled-in", note: "Three new signs: == asks whether two values are equal, && means \"and\", and !newsletter is true when newsletter is false." },
    ] },
    { after: "step-2-for-is-the-only-loop", exercises: [
      { id: "basics/06-letters-not-bytes" },
      { id: "basics/11-skip-and-stop", note: "One new word: continue leaves out the rest of this turn and goes on with the next one." },
    ] },
    { after: "step-3-integer-division-carefully", exercises: [{ id: "basics/04-cents-as-text" }, { id: "basics/10-days-to-goal" }] },
    { after: "step-3-two-return-values-and-errors-as-values", exercises: [
      { id: "basics/03-split-the-bill" },
      { id: "basics/08-leave-early", note: "One new sign: || means \"or\"." },
      { id: "basics/09-pick-a-fee", note: "A switch can also compare one value: after switch method, each case names a text that it stands for." },
    ] },
    { after: "step-4-put-the-pieces-together", exercises: [
      { id: "basics/12-result-and-error", note: "strconv.Atoi turns a text such as \"15\" into the number 15. It returns an error when the text isn't a number." },
    ] },
    { after: "step-5-names-for-the-results", exercises: [{ id: "basics/13-name-the-results" }] },
  ],
  "part-1/02-intermediate-go.mdx": [
    { after: "step-2-named-or-positional-literals", exercises: [
      { id: "types/01-no-broken-accounts", note: "errors.New(\"…\") makes an error with a fixed message. strings.TrimSpace removes the spaces around a text." },
    ] },
    { after: "step-2-copy-or-address", exercises: [{ id: "types/02-the-lost-deposit" }] },
    { after: "step-4-choose-a-receiver", exercises: [{ id: "types/05-built-from-parts" }] },
    { after: "step-2-the-consumer-writes-the-interface", exercises: [{ id: "types/07-ask-for-little" }] },
    { after: "step-3-satisfaction-in-practice", exercises: [
      { id: "types/06-print-it-nicely", note: "You can cut a text: s[2:] is everything from position 2 to the end." },
    ] },
    { after: "step-5-any-is-the-empty-interface", exercises: [
      { id: "types/08-which-type-is-it", note: "A type switch starts with switch v := value.(type). Each case names a type, and in that case v has this type." },
    ] },
    { after: "step-6-the-nil-interface-trap", exercises: [{ id: "types/11-nil-that-isnt" }] },
    { after: "step-3-wrapping-and-asking-was-it-this-error", exercises: [{ id: "types/09-was-it-this-error" }] },
    { after: "step-4-errors-that-carry-data", exercises: [{ id: "types/10-an-error-with-facts" }] },
    { after: "step-1-a-slice-is-a-view-onto-an-array", exercises: [
      { id: "collections/01-most-recent", note: "Without a second number, a slice goes to the end: items[2:]. max(a, b) gives the larger of two numbers." },
    ] },
    { after: "step-2-what-append-does", exercises: [
      { id: "collections/02-running-balance" },
      { id: "collections/05-any-number", note: "amounts ...int accepts any number of ints, even none. Inside the function, amounts is a slice." },
    ] },
    { after: "step-3-when-two-slices-overwrite-each-other", exercises: [
      { id: "collections/03-remove-one", note: "The dots in append(a, b...) add every item of b, one by one." },
      { id: "collections/04-sorted-copy", note: "slices.Sort sorts from small to large, and slices.Reverse turns the order around. Both change the slice you give them." },
      { id: "collections/11-separate-rows", note: "[][]bool is a slice whose items are slices themselves: one for each row." },
    ] },
    { after: "step-4-a-map-lookup-returns-a-zero-when-the-key-is-missing", exercises: [
      { id: "collections/07-missing-or-zero" },
      { id: "collections/06-count-words", note: "strings.Fields cuts a text into its words. strings.ToLower makes every letter small." },
    ] },
    { after: "step-5-iteration-order-is-deliberately-random", exercises: [
      { id: "collections/08-steady-order", note: "A strings.Builder collects text piece by piece. fmt.Fprintf(&b, …) adds to it, and b.String() gives you the whole text." },
    ] },
    { after: "step-6-maps-are-not-safe-for-concurrent-writes", exercises: [
      { id: "collections/09-group-by-day", note: "The values of a map can be slices. []Payment{p} is a new slice with one payment in it." },
      { id: "collections/10-first-time-only", note: "A set only remembers whether it has seen something. In Go, that's a map[string]bool." },
    ] },
  ],
  "part-1/03-data-semantics.mdx": [
    { after: "step-2-assignment-copies", exercises: [{ id: "types/03-fee-for-everyone" }] },
    { after: "step-5-a-value-that-may-not-be-there", exercises: [{ id: "types/04-optional-limit" }] },
  ],
  "part-1/04-concurrency.mdx": [
    { after: "step-6-closing-a-channel-and-ranging-over-it", exercises: [
      { id: "together/03-close-when-done", note: "defer saves a call for later: it runs when the function around it returns, wherever that happens." },
    ] },
    { after: "step-3-mutexes-in-real-code", exercises: [
      { id: "together/02-one-at-a-time" },
      { id: "functions/05-last-thing-first", note: "A function can have several defers. They run in reverse order: the last one goes first." },
    ] },
    { after: "step-5-syncwaitgroup", exercises: [{ id: "together/01-wait-for-them" }] },
    { after: "step-1-worker-pool--cap-how-much-runs-at-once", exercises: [
      { id: "together/04-only-a-few-at-once", note: "This is a second way to get what a worker pool gives you. struct{}{} is a value that holds nothing; here, it only stands for a permit." },
    ] },
  ],
  "part-1/05-generics.mdx": [
    { after: "step-3-a-complete-runnable-example", exercises: [
      { id: "functions/02-keep-what-matches", note: "want is a function that you're given. want(item) answers true or false." },
    ] },
  ],
  "part-1/06-functional-go.mdx": [
    { after: "step-1-a-function-is-a-value", exercises: [
      { id: "functions/04-try-again", note: "for range attempts repeats that many times. errors.Is also finds an error that is wrapped in another one." },
    ] },
    { after: "step-2-closures-functions-that-remember", exercises: [{ id: "functions/01-remember-the-count" }] },
    { after: "middleware-combinators--the-functional-go-you-already-write", exercises: [{ id: "functions/03-wrap-it" }] },
  ],
  "part-1/07-context-package.mdx": [
    { after: "step-3-ctxerr-two-possible-answers", exercises: [
      { id: "together/05-stop-when-told", note: "job, open := <-jobs also tells you whether the channel is still open. When open is false, no more jobs will come." },
    ] },
  ],
  "part-1/13-design-patterns-go.mdx": [
    { after: "3-sealed-sum-types", exercises: [{ id: "types/13-only-real-statuses" }] },
  ],
  "part-2/02-error-handling-at-scale.mdx": [
    { after: "recover-in-middleware", exercises: [
      { id: "types/12-panic-at-the-border", note: "The result has a name, err. A deferred function can still set it, even after a panic." },
    ] },
  ],
};

const isHeading = (/** @type {any} */ node) => node.type === "element" && /^h[1-3]$/.test(node.tagName);
const opensNext = (/** @type {any} */ node) => node.tagName === "hr" || node.name === "MentalModel" || (node.type === "text" && !node.value.trim());
const attribute = (/** @type {string} */ name, /** @type {string} */ value) => ({ type: "mdxJsxAttribute", name, value });

/**
 * Puts the cards into a chapter while it is compiled. Adding them in the page
 * would change the text before React has taken it over.
 * @param {{ path?: string }} options
 */
export function rehypeDojoCards({ path = "" } = {}) {
  return (/** @type {any} */ tree) => {
    const places = DOJO_PLACES[path];
    if (!places) return;
    const known = new Map(readTracks().tracks.flatMap((t) => t.exercises.map((e) => [`${t.id}/${e.slug}`, e])));
    for (const { after, exercises } of places) {
      const at = tree.children.findIndex((/** @type {any} */ n) => isHeading(n) && n.properties?.id === after);
      if (at < 0) throw new Error(`${path} has no step "${after}" (lib/dojo-places.mjs)`);
      let next = tree.children.findIndex((/** @type {any} */ n, /** @type {number} */ i) => i > at && isHeading(n));
      if (next < 0) next = tree.children.length;
      // A line, or the picture under it, belongs to what comes next.
      while (next > at + 1 && opensNext(tree.children[next - 1])) next--;
      const cards = exercises.map(({ id, note }) => {
        const e = known.get(id);
        if (!e) throw new Error(`There is no exercise ${id} (lib/dojo-places.mjs)`);
        return {
          type: "mdxJsxFlowElement", name: "DojoCard", children: [],
          attributes: [attribute("id", id), attribute("title", e.title), ...(note ? [attribute("note", note)] : [])],
        };
      });
      tree.children.splice(next, 0, ...cards);
    }
  };
}
