import verified from "@/content/_verified.json";
import { hasCurrentBuild } from "@/lib/verification.mjs";
import type { Chapter } from "@/lib/manifest";

type Verified = {
  toolchain: string;
  checked: string;
  chapters: Record<string, { built: number; failed: number; updated: string; sourceHash?: string; checked?: string; deferred?: number; skipped?: number }>;
};

const V = verified as Verified;

const fmt = (iso: string) =>
  new Date(`${iso}T00:00:00Z`).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });

/* The line above a chapter title: what was actually checked. Every number comes from content/_verified.json, which only
   `pnpm verify:record` writes after a real strict build of every snippet, so
   the badge never claims more than a run proved. */
export function ChapterMeta({ chapter, sourceHash }: { chapter: Chapter; sourceHash: string }) {
  const v = V.chapters[chapter.path];
  const go = V.toolchain.replace(/^go/, "Go ");
  if (!hasCurrentBuild(v, sourceHash)) return null;
  return (
    <div className="chmeta">
      <span
        className="chmeta-verified"
        title={`${v.built} standalone standard-library programs compiled with ${V.toolchain} on ${fmt(v.checked ?? V.checked)}. Compilation does not verify runtime behavior or displayed output. ${v.deferred ?? 0} third-party programs deferred; ${v.skipped ?? 0} intentional examples excluded.`}
      >
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
          <path d="M20 6 9 17l-5-5" />
        </svg>
        {v.built > 0 ? (
          <>
            {v.built} stdlib program{v.built === 1 ? "" : "s"} compiled on {go}
          </>
        ) : (
          <>Checked against {go}</>
        )}
        <span className="chmeta-dot" aria-hidden>·</span>
        checked {fmt(v.checked ?? V.checked)}
      </span>
    </div>
  );
}
