/* What dojo answers (tools/dojo/web.go). The page and dojo share one address,
   so another website can neither read this nor change anything. */

export interface DeskFile { name: string; text: string; version: string }
export interface DeskItem { id: string; title: string; done: boolean }
export interface DeskTrack { title: string; exercises: DeskItem[] }
export interface DeskList {
  tracks: DeskTrack[]; open: string;
  /** The version of Go, the workspace and the reader's editor ("" when dojo knows none). */
  go: string; folder: string; editor: string;
}
export interface DeskPage {
  id: string; title: string; task: string; example: string; lesson: string; explain: string;
  hints: string[]; hintCount: number; done: boolean; files: DeskFile[]; editor: string;
}
export interface DeskResult {
  passed: boolean; /** The program had to be stopped. */ stuck: boolean; build: string[] | null; panicked: boolean; log: string[] | null; ms: number;
  rules: { name: string; ok: boolean; details: string[] | null; more: number }[];
}

/** dojo isn't running, or this copy of the book was started without it. */
export class NoDojo extends Error {}
/** The file on disk is newer than the text in the browser. */
export class Changed extends Error {
  constructor(readonly files: DeskFile[]) { super("changed"); }
}

/** `last` is for a request that has to arrive although the page is closing. */
export async function ask<T>(path: string, body?: object, last = false): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/dojo/api/${path}`, body && { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), keepalive: last });
  } catch {
    throw new NoDojo();
  }
  if (!res.headers.get("Content-Type")?.startsWith("application/json")) throw new NoDojo();
  const data = await res.json();
  if (res.status === 409) throw new Changed(data.files);
  if (!res.ok) throw new Error(data.error);
  return data;
}
