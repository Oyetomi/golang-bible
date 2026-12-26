import assert from "node:assert/strict";
import { test } from "node:test";
import { serialize } from "next-mdx-remote/serialize";
import frontmatter from "../lib/frontmatter.mjs";
import { remarkLiteralDataKeys } from "../lib/mdx-data-keys.mjs";
import { remarkKeepIndent } from "../lib/mdx-keep-indent.mjs";

test("YAML frontmatter preserves strings and literal chapter metadata without executing code", () => {
  const parsed = frontmatter('---\ntitle: "A: chapter"\npart: 1\nprerequisites: [preflight]\n---\n## Start');
  assert.deepEqual(parsed.data, { title: "A: chapter", part: 1, prerequisites: ["preflight"] });
  assert.equal(parsed.content, "## Start");
  assert.equal(frontmatter("# No frontmatter").content, "# No frontmatter");
  assert.throws(() => frontmatter("---\n- invalid\n---\nbody"), /mapping/);
  assert.throws(() => frontmatter("---\ntitle: !!js/function 'process.exit(1)'\n---\nbody"));
});

test("authored animation data survives MDX filtering while global accesses are rejected", async () => {
  const options = { blockJS: false, blockDangerousJS: true, mdxOptions: { remarkPlugins: [remarkLiteralDataKeys] } };
  const compiled = await serialize('<Scene actors={[{ id: "client", http: "HTTP request", process: "a label" }]} />', options);
  assert.match(compiled.compiledSource, /HTTP request/);
  await assert.rejects(serialize('<span>{process.env.HOME}</span>', options), /Security/);
  await assert.rejects(serialize('<Scene data={{http}} />', options), /Security/);
});

test("code inside a component prop keeps the indentation it has in the file", async () => {
  const code = 'func main() {\n\tif ok {\n\t\tfmt.Printf("a\\\\tb \\\\\\\\ \\`x\\` \\${y}\\\\n")\n\t}\n}';
  const source = "<Lab\n  starter={`" + code + "`}\n/>";
  const propOf = async (remarkPlugins: unknown[]) => {
    const { compiledSource } = await serialize(source, { blockJS: false, mdxOptions: { remarkPlugins } } as never);
    const literal = compiledSource.match(/starter: (`(?:[^`\\]|\\[\s\S])*`)/)?.[1];
    assert.ok(literal, "the compiled page has the literal");
    return (0, eval)(literal) as string;
  };
  const want = (0, eval)("`" + code + "`") as string;
  assert.notEqual(await propOf([]), want, "the parser no longer removes indentation, so remarkKeepIndent can go");
  assert.equal(await propOf([remarkKeepIndent]), want);
});
