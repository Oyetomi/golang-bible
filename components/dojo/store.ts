"use client";

import { useSyncExternalStore } from "react";
import { ask, type DeskList } from "./api";

/** What is happening to the exercise that is open, for the line at the bottom of the window. */
export interface Now {
  title: string; file: string; saved: boolean;
  phase: "ready" | "checking" | "passed" | "failed" | "build" | "stuck" | "problem";
  held: number; total: number;
}
interface Store {
  /** The exercise beside the chapter. */
  open: { id: string; note?: string } | null;
  done: ReadonlySet<string>;
  list: DeskList | null;
  /** Whether dojo answers. "unknown" until it was asked. */
  dojo: "unknown" | "on" | "off";
  now: Now | null;
}
let state: Store = { open: null, done: new Set(), list: null, dojo: "unknown", now: null };
const first: Store = state;
const listeners = new Set<() => void>();
const set = (next: Partial<Store>) => { state = { ...state, ...next }; listeners.forEach((l) => l()); };

export function useDojo(): Store {
  return useSyncExternalStore((l) => { listeners.add(l); return () => listeners.delete(l); }, () => state, () => first);
}
export const openDojo = (id: string, note?: string) => set({ open: { id, note } });
export const closeDojo = () => set({ open: null });
export const report = (now: Now | null) => set({ now });
export const dojoIsOff = () => set({ dojo: "off" });

export async function loadList(): Promise<DeskList> {
  try {
    const list = await ask<DeskList>("list");
    set({ list, dojo: "on", done: new Set(list.tracks.flatMap((t) => t.exercises.filter((e) => e.done).map((e) => e.id))) });
    return list;
  } catch (e) {
    dojoIsOff();
    throw e;
  }
}

/** Keeps the ticks and the status line right, also when you solve something in
    Zed or in a terminal. dojo marks the pages it serves with a cookie, so a
    book that runs without it is never asked. */
export function followDojo() {
  const look = () => {
    if (document.hidden) return;
    if (document.cookie.includes("dojo=1")) loadList().catch(() => {});
    else dojoIsOff();
  };
  look();
  const timer = setInterval(look, 10_000);
  document.addEventListener("visibilitychange", look);
  return () => { clearInterval(timer); document.removeEventListener("visibilitychange", look); };
}
