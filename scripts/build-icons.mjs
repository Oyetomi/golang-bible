// Writes every logo file from the one drawing below: node scripts/build-icons.mjs
//
// The tile is the gopher's face, looking down at an open book. By day the face
// is bright; the dark version is the same gopher at night. The small mark, for
// tabs and the sidebar, leaves out the nose: at 16 pixels it is only a smudge.
import { writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const at = (...p) => join(root, ...p);
// sharp comes with Next.js
const sharp = createRequire(createRequire(import.meta.url).resolve("next/package.json"))("sharp");

const stops = (id, dir, ...list) =>
  `<linearGradient id="${id}" x1="${dir[0]}" y1="${dir[1]}" x2="${dir[2]}" y2="${dir[3]}">${list.map(([o, c]) => `<stop offset="${o}" stop-color="${c}"/>`).join("")}</linearGradient>`;
const day = { face: ["#4fd3f1", "#009cc4"], cover: ["#0f5f8c", "#0a4568"], page: ["#fff", "#f4f1ea", "#d9d3c6"], snout: "#f3d9b4" };
const night = { face: ["#12536e", "#082c3d"], cover: ["#00add8", "#007a9b"], page: ["#fff", "#eef1f3", "#c6cdd3"], snout: "#ecd0a6", edge: 0.16 };
const both = ([a, b]) => [[0, a], [1, b]];
const paper = ([a, b, c]) => [[0, a], [0.8, b], [1, c]];
const defs = (t, id, radius) =>
  `<defs>${stops(id + "face", [0, 0, 0, 1], ...both(t.face))}${stops(id + "cover", [0, 0, 0, 1], ...both(t.cover))}${stops(id + "left", [0, 0, 1, 0], ...paper(t.page))}${stops(id + "right", [1, 0, 0, 0], ...paper(t.page))}${stops(id + "ribbon", [0, 0, 0, 1], [0, "#ffd978"], [1, "#e0a52f"])}<clipPath id="${id}tile"><rect width="64" height="64" rx="${radius}"/></clipPath></defs>`;

const gopher = (t, id, nose) => `
    <circle cx="20" cy="23" r="11.5" fill="#fff"/><circle cx="44" cy="23" r="11.5" fill="#fff"/>
    <circle cx="23" cy="27" r="5.4" fill="#10202e"/><circle cx="41" cy="27" r="5.4" fill="#10202e"/>
    <circle cx="24.8" cy="25" r="1.8" fill="#fff"/><circle cx="42.8" cy="25" r="1.8" fill="#fff"/>${
      nose ? `\n    <ellipse cx="32" cy="39.5" rx="8" ry="5.5" fill="${t.snout}"/><ellipse cx="32" cy="35.2" rx="3.4" ry="2.4" fill="#10202e"/>` : ""
    }
    <path d="M-9 47 C11 39 25 40.5 32 48 C39 40.5 53 39 73 47 V73 H-9 Z" fill="url(#${id}cover)"/>
    <path d="M5 42 C14 37 26 38.5 32 45 V59.5 C26 54.5 14 53.5 5 57 Z" fill="url(#${id}left)"/>
    <path d="M59 42 C50 37 38 38.5 32 45 V59.5 C38 54.5 50 53.5 59 57 Z" fill="url(#${id}right)"/>
    <path d="M45 38.9 q3.5 -.2 7 .3 V51.6 l-3.5 -3.2 l-3.5 3.2 z" fill="url(#${id}ribbon)"/>`;

const tile = ({ theme = day, id = "", nose = true, radius = 15, scale = 1 }) => `${defs(theme, id, radius)}
  <g clip-path="url(#${id}tile)">
    <rect width="64" height="64" fill="url(#${id}face)"/>
    <g transform="translate(${32 - 32 * scale} ${32 - 32 * scale}) scale(${scale})">${gopher(theme, id, nose)}
    </g>
  </g>${theme.edge ? `\n  <rect x=".5" y=".5" width="63" height="63" rx="${radius - 0.5}" fill="none" stroke="#fff" stroke-opacity="${theme.edge}"/>` : ""}`;
const file = (body) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img" aria-label="The Go Bible">
  ${body}
</svg>
`;

const logo = file(tile({}));
const logoDark = file(tile({ theme: night }));
const mark = file(tile({ nose: false }));
// A browser tab follows the system's setting, not the site's switch.
const tab = file(`<style>.night{display:none}@media (prefers-color-scheme:dark){.day{display:none}.night{display:inline}}</style>
  <g class="day">${tile({ nose: false, id: "d-" })}</g>
  <g class="night">${tile({ theme: night, nose: false, id: "n-" })}</g>`);
// Phones cut their own corners, and may cut as far in as a circle.
const square = file(tile({ radius: 0 }));
const maskable = file(tile({ radius: 0, scale: 0.8 }));
const png = (source, size) => sharp(Buffer.from(source), { density: (72 * size) / 64 }).resize(size, size).png().toBuffer();

const files = {
  "public/logo.svg": logo,
  "public/logo-dark.svg": logoDark,
  "public/mark.svg": mark,
  "public/mark-dark.svg": file(tile({ theme: night, nose: false })),
  "public/icon-maskable.svg": maskable,
  "public/icon-512.png": await png(logo, 512),
  "app/icon.svg": tab,
  "app/apple-icon.png": await png(square, 180),
  ".github/assets/go-bible-icon.svg": logo,
  ".github/assets/go-bible-icon-dark.svg": logoDark,
};
for (const [name, body] of Object.entries(files)) writeFileSync(at(name), body);

// An .ico file is a small table followed by the PNGs.
const sizes = [16, 32, 48];
const images = await Promise.all(sizes.map((s) => png(mark, s)));
const head = Buffer.alloc(6 + 16 * sizes.length);
head.writeUInt16LE(1, 2);
head.writeUInt16LE(sizes.length, 4);
let offset = head.length;
sizes.forEach((s, i) => {
  const e = 6 + 16 * i;
  head.writeUInt8(s, e);
  head.writeUInt8(s, e + 1);
  head.writeUInt16LE(1, e + 4);
  head.writeUInt16LE(32, e + 6);
  head.writeUInt32LE(images[i].length, e + 8);
  head.writeUInt32LE(offset, e + 12);
  offset += images[i].length;
});
writeFileSync(at("app/favicon.ico"), Buffer.concat([head, ...images]));
console.log("Wrote the logo, the favicon and the app icons.");
