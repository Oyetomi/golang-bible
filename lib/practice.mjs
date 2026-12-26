import fs from "node:fs";
import path from "node:path";

/**
 * @typedef {object} Exercise
 * @property {string} slug     folder name, such as "01-welcome"
 * @property {string} name     what a reader types, such as "welcome"
 * @property {string} title
 * @property {string} lesson
 * @property {string} task
 * @property {string} [example]
 * @property {string[]} edit
 * @property {boolean} [race]
 * @property {string[]} hints
 * @property {string} explain
 */

/**
 * @typedef {object} Track
 * @property {string} id
 * @property {string} title
 * @property {number} order
 * @property {"exercises" | "project"} kind  separate exercises, or steps of one program
 * @property {string} about
 * @property {Exercise[]} exercises
 */

const read = (/** @type {string[]} */ ...parts) => JSON.parse(fs.readFileSync(path.join(...parts), "utf8"));

/**
 * Reads the practice tracks in the order the runner (tools/bible) shows them.
 *
 * A track can be half written. It then ends before its first unfinished
 * exercise, or is left out when nothing is ready, and `unfinished` says why.
 *
 * @param {string} [root]
 * @returns {{ tracks: Track[], unfinished: string[] }}
 */
export function readTracks(root = path.join(process.cwd(), "exercises")) {
  /** @type {Track[]} */
  const tracks = [];
  /** @type {string[]} */
  const unfinished = [];
  const folders = fs.readdirSync(root, { withFileTypes: true }).filter((entry) => entry.isDirectory());
  for (const { name: id } of folders) {
    try {
      const track = { id, ...read(root, id, "track.json"), exercises: [] };
      tracks.push(track);
      for (const slug of fs.readdirSync(path.join(root, id)).filter((name) => /^\d+-/.test(name)).sort()) {
        const exercise = read(root, id, slug, "exercise.json");
        for (const part of ["tests", "reference"]) fs.accessSync(path.join(root, id, slug, part));
        track.exercises.push({ slug, name: slug.replace(/^\d+-(\d+-)?/, ""), ...exercise });
      }
    } catch (error) {
      unfinished.push(`${id}: ${error instanceof Error ? error.message : error}`);
    }
  }
  return {
    tracks: tracks.filter((track) => track.exercises.length > 0).sort((a, b) => a.order - b.order),
    unfinished,
  };
}

/**
 * Finds one of the workshops, the exercises with a notebook on /practice.
 *
 * @param {string} name
 */
export function readWorkshop(name) {
  const workshop = readTracks().tracks.find((track) => track.id === "workshops")?.exercises.find((exercise) => exercise.name === name);
  if (!workshop) throw new Error(`There is no workshop called "${name}" in exercises/workshops.`);
  return workshop;
}
