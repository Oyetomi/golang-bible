/**
 * Run non-critical DOM enhancement after the browser has painted and has
 * spare time. Long chapters contain dozens of code blocks; running the
 * enhancers synchronously during hydration makes navigation feel sluggish.
 * The timeout is a ceiling: under load the work still runs, just later.
 */
type IdleWindow = Window & {
  requestIdleCallback?: (cb: () => void, opts?: { timeout?: number }) => number;
  cancelIdleCallback?: (id: number) => void;
};

export function scheduleIdle(fn: () => void, timeout = 800): () => void {
  if (typeof window === "undefined") return () => {};
  const w = window as IdleWindow;
  if (typeof w.requestIdleCallback === "function") {
    const id = w.requestIdleCallback(() => fn(), { timeout });
    return () => w.cancelIdleCallback?.(id);
  }
  const id = window.setTimeout(fn, 0);
  return () => window.clearTimeout(id);
}
