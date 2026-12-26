import assert from "node:assert/strict";
import { test } from "node:test";
import * as profileModule from "../lib/gamification";
const profile = (profileModule as { default?: typeof profileModule }).default ?? profileModule;

test("chapter completion rewards once even after unmarking, and solved checks persist", () => {
  const savedWindow = Object.getOwnPropertyDescriptor(globalThis, "window");
  const savedStorage = Object.getOwnPropertyDescriptor(globalThis, "localStorage");
  const values = new Map<string, string>();
  Object.defineProperty(globalThis, "window", { configurable: true, value: new EventTarget() });
  Object.defineProperty(globalThis, "localStorage", { configurable: true, value: {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
  } });
  try {
    profile.recordChapter("test-chapter");
    const earned = profile.getProfile().xp;
    profile.unrecordChapter("test-chapter");
    profile.recordChapter("test-chapter");
    assert.equal(profile.getProfile().xp, earned);
    profile.recordQuickCheck("chapter-a::specific-check");
    const once = profile.getProfile().xp;
    profile.recordQuickCheck("chapter-a::specific-check");
    assert.equal(profile.getProfile().xp, once);
    assert.ok(profile.getProfile().solvedQuickChecks.includes("chapter-a::specific-check"));
    assert.ok(!profile.getProfile().solvedQuickChecks.includes("chapter-b::specific-check"));
  } finally {
    if (savedWindow) Object.defineProperty(globalThis, "window", savedWindow); else Reflect.deleteProperty(globalThis, "window");
    if (savedStorage) Object.defineProperty(globalThis, "localStorage", savedStorage); else Reflect.deleteProperty(globalThis, "localStorage");
  }
});
