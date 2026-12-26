import assert from "node:assert/strict";
import { after, test } from "node:test";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { ustarEntry } from "../lib/ustar.mjs";

const temp = fs.mkdtempSync(path.join(os.tmpdir(), "go-bible-ustar-"));
after(() => fs.rmSync(temp, { recursive: true, force: true }));

const of = (length: number) => "x".repeat(length);
/** Every way a path can sit against the two limits, with contents that name it. */
const files = new Map([
  "short.txt",
  `${of(95)}.txt`, // 99 bytes, no folder
  `a/${of(98)}`, // exactly 100
  `a/${of(100)}`, // 102: the name field is full
  `${of(155)}/${of(100)}`, // both fields are full
  `${of(50)}/${of(50)}/${of(50)}/${of(100)}`, // several slashes
  `${of(40)}/é/${"é".repeat(40)}/${of(30)}.go`, // limits count bytes, not letters
  "go-bible-practice/exercises/disputes/02-before-the-deadline/reference/internal/disputes/httpapi/evidence_handler_test.go",
].map((name) => [name, `contents of ${name}\n`] as const));

const archive = path.join(temp, "long.tar");
const build = () => Buffer.concat([...[...files].flatMap(([name, text]) => ustarEntry(name, Buffer.from(text))), Buffer.alloc(1024)]);
fs.writeFileSync(archive, build());

test("long paths come back whole from the system tar", () => {
  const out = path.join(temp, "system");
  fs.mkdirSync(out);
  execFileSync("tar", ["-xf", archive, "-C", out]);
  for (const [name, text] of files) assert.equal(fs.readFileSync(path.join(out, name), "utf8"), text);
});

test("long paths come back whole from Go's archive/tar", () => {
  const program = path.join(temp, "list.go");
  fs.writeFileSync(program, `package main

import (
	"archive/tar"
	"encoding/json"
	"io"
	"os"
)

func main() {
	files := map[string]string{}
	for r := tar.NewReader(os.Stdin); ; {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			panic(err)
		}
		data, err := io.ReadAll(r)
		if err != nil {
			panic(err)
		}
		files[h.Name] = string(data)
	}
	json.NewEncoder(os.Stdout).Encode(files)
}
`);
  const listed = execFileSync("go", ["run", program], { input: fs.readFileSync(archive), encoding: "utf8" });
  assert.deepEqual(JSON.parse(listed), Object.fromEntries(files));
});

test("the same files always give the same bytes", () => {
  assert.deepEqual(build(), fs.readFileSync(archive));
});

test("a path that can't fit is refused by name", () => {
  for (const name of [of(101), `a/${of(101)}`, `${of(156)}/${of(100)}`, `${of(120)}/`]) {
    assert.throws(() => ustarEntry(name, Buffer.alloc(0)), new RegExp(name.replace("/", "\\/")));
  }
});
