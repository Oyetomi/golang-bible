import { chapters } from "@/lib/manifest";
import { buildGlossary, entryHtml, letterOf } from "@/lib/glossary.mjs";
import { GlossaryTools } from "./GlossaryTools";
import "./glossary.css";

export const metadata = {
  title: "Glossary",
  description: "Every term The Go Bible defines, from A to Z, in plain words, with links to the chapters that explain it.",
};

/* The list is built once, when the site is built. Each letter is one string of
   HTML and not a tree of components, because Next.js sends a tree to the
   browser twice: as HTML and again as data. lib/glossary.mjs escapes all text. */
export default function GlossaryPage() {
  const entries = buildGlossary(chapters);
  const letters = [...new Set(entries.map(letterOf))];
  return (
    <article className="prose gls">
      <p className="practice-kicker">The words this book uses</p>
      <h1>Glossary</h1>
      <p className="practice-lead">
        {entries.length} terms from A to Z. Each definition comes from the chapter where the word is needed, and a link takes you there.
      </p>
      <GlossaryTools letters={letters} />
      <div id="glossary-list">
        {letters.map((letter) => (
          <section className="gls-letter" key={letter}>
            <h2 id={`letter-${letter.toLowerCase()}`}>{letter}</h2>
            <dl dangerouslySetInnerHTML={{ __html: entries.filter((entry) => letterOf(entry) === letter).map(entryHtml).join("") }} />
          </section>
        ))}
      </div>
    </article>
  );
}
