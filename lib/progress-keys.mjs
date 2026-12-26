/** Stable, chapter-scoped identity. Prediction snippets disambiguate generic prompts. */
export function progressKey(slug, kind, label, code = "") {
  return JSON.stringify([slug, kind, label, code]);
}

/* The in-page security range labs (BountyLab/RangeLab) and HackLab record
   directly into profile.solvedLabs as `<chapter>:<flag>` — they never went
   through progressKey. Their chapter is the lab's title (the range labs prefix
   it with "Range: "), so the Scoreboard task id must equal that recorded
   prefix exactly; these maps are the single source of truth shared by the
   components (which record) and lib/course-facts.mjs (which extracts tasks). */
export const BOUNTY_LAB_TITLES = {
  race: "TOCTOU Race Condition: Balance Overrun",
  ssrf: "SSRF to Cloud Metadata (IMDSv1)",
  cors: "Reflected Origin & Credential Theft",
  poison: "Web Cache Poisoning: Unkeyed Forwarded Host",
  smuggle: "HTTP Request Smuggling: CL.TE Pipeline Desync",
  oauth: "OAuth 2.1: Redirect URI Tampering & Code Exfiltration",
  clickjacking: "Clickjacking: Unframed Transfer Portal",
  csp: "Permissive CSP & Missing Security Headers",
};

export const RANGE_LAB_TITLES = {
  bola: "One login, every account",
  list: "The list that lists everything",
  tenant: "Whose tenant is it?",
  window: "The permission change in flight",
};

/** The chapter string both range-lab components record (and the extractor emits): `Range: <title>`. */
export function rangeLabChapter(title) {
  return `Range: ${title}`;
}

export function taskSolved(task, profile) {
  if (!profile) return false;
  const keys = task.kind === "lab" ? profile.solvedLabs
    : task.kind === "exercise" ? profile.solvedExercises : profile.solvedQuickChecks;
  return keys.some((key) => key === task.id || key.startsWith(task.id + ":") ||
    (task.legacyKey && (key === task.legacyKey || key.startsWith(task.legacyKey + ":"))));
}
