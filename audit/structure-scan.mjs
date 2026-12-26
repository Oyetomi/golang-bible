// Structural triage scan for the all-chapters improvement campaign.
// Read-only: reports component coverage + lab tiers per chapter.
import fs from "node:fs";
import path from "node:path";
import { courseElements, literalProp } from "../lib/course-facts.mjs";

const manifest = JSON.parse(fs.readFileSync("content/_manifest.json", "utf8"));
const COMPONENTS = [
  "Scene", "ExecTimeline", "CodeWalk", "GoPlayground", "Exercise", "QuickCheck",
  "PredictLab", "ELI5", "Define", "UnderTheHood", "BeforeAfter", "ConceptGrid",
  "Gotcha", "SpacedRecall", "ChapterTabs", "WorkshopCard", "RuntimeStage",
];

const ANIM_COMPONENTS = [
  "RuntimeStage", "FundamentalsWorkbench", "SliceWorkbench", "ConcurrencyWorkbench", "AlgoGrid",
  "ActorAnim", "AofTapeAnim", "BankAnim", "BurnAnim", "CacheAnim", "CgroupAnim", "ChannelAnim",
  "CinemaAnim", "CircuitAnim", "CryptoAnim", "DPTableAnim", "DurabilityAnim", "EnvelopeAnim",
  "ErrorChainAnim", "ExpiryAnim", "FloatCentsAnim", "GCAnim", "GoroutineAnim", "GraphAnim",
  "HttpAnim", "IfaceWordsAnim", "InterfaceAnim", "IsolationAnim", "JourneyAnim", "LedgerAnim",
  "LinkedListAnim", "LockAnim", "LockLanesAnim", "LocksmithAnim", "LRUAnim", "MapAnim",
  "OdometerAnim", "OnionAnim", "OutboxAnim", "OverlayAnim", "PacketAnim", "PlanAnim", "PoolAnim",
  "PostRoomAnim", "ProcAnim", "PubSubAnim", "RaceAnim", "RateLimitAnim", "ReconcileAnim",
  "RelationAnim", "RendezvousAnim", "RolloutAnim", "RoundTripAnim", "SagaAnim", "SchedulerAnim",
  "ShopCacheAnim", "ShutdownAnim", "SignAnim", "SliceAnim", "SlidingWindowAnim", "SqlAnim",
  "StackHeapAnim", "StackQueueAnim", "StreamAnim", "TerminalAnim", "TreeAnim", "TwoClocksAnim",
  "CorsAnim", "SsrfAnim", "CachePoisonAnim", "SmuggleAnim", "OAuthRedirectAnim", "IdorScopeAnim", "ClosureAnim",
];

const rows = [];
for (const ch of manifest) {
  const src = fs.readFileSync(path.join("content", ch.path), "utf8");
  const lines = src.split("\n").length;
  const counts = {};
  for (const name of COMPONENTS) counts[name] = 0;
  const nodes = courseElements(src, [...COMPONENTS, ...ANIM_COMPONENTS]);
  let animCount = 0;
  for (const node of nodes) {
    if (node.name in counts) counts[node.name]++;
    if (ANIM_COMPONENTS.includes(node.name)) animCount++;
  }
  const hasStops = /^\*Stop \d+ of \d+\.\*/m.test(src);
  const goBlocks = [...src.matchAll(/```go[^\n]*\n([\s\S]*?)```/g)].map((m) => m[1].trim().split("\n").length);
  const longestGo = Math.max(0, ...goBlocks);
  const labs = courseElements(src, ["Lab"]);
  const lab = labs[0];
  const labInfo = lab
    ? {
        verify: literalProp(lab, "verify") ?? "(none)",
        expect: typeof literalProp(lab, "expect") === "string" ? "yes" : "no",
      }
    : null;
  const flags = [];
  if (!counts.Scene) flags.push("no-Scene");
  if (!counts.ExecTimeline) flags.push("no-ExecTimeline");
  if (!labs.length) flags.push("no-Lab");
  if (counts.CodeWalk === 0 && longestGo > 28) flags.push("long-code-no-CodeWalk");
  if (labInfo && labInfo.verify === "self-check" && labInfo.expect === "no") flags.push("selfcheck-no-expect");
  if (!counts.Define && !counts.ELI5) flags.push("no-Define/ELI5");
  if (!animCount) flags.push("no-anim");
  if (!hasStops) flags.push("no-stops");
  rows.push({ ch, lines, counts, animCount, hasStops, longestGo, labInfo, flags });
}

const out = [];
out.push("# Structural inventory (campaign triage)");
out.push("");
out.push("| chapter | lines | longest Go | Scene | ELT | anims | stops | Walk | Play | Ex | QC | Define | UTH | Lab | flags |");
out.push("|---|---:|---:|---:|---:|---:|---|---:|---:|---:|---:|---:|---:|---|---|");
for (const r of rows) {
  const c = r.counts;
  const lab = r.labInfo ? `${r.labInfo.verify}${r.labInfo.expect === "yes" ? "" : "/no-expect"}` : "—";
  out.push(`| ${r.ch.path} | ${r.lines} | ${r.longestGo} | ${c.Scene} | ${c.ExecTimeline} | ${r.animCount} | ${r.hasStops ? "yes" : "no"} | ${c.CodeWalk} | ${c.GoPlayground} | ${c.Exercise} | ${c.QuickCheck} | ${c.Define} | ${c.UnderTheHood} | ${lab} | ${r.flags.join(", ")} |`);
}
fs.mkdirSync("audit", { recursive: true });
fs.writeFileSync("audit/structure-inventory.md", out.join("\n") + "\n");

const list = (pred) => rows.filter(pred).map((r) => `${r.ch.path} (${r.flags.join(",")})`);
const show = (title, items) => {
  if (!items.length) return;
  console.log(`\n${title} — ${items.length}:`);
  for (const it of items) console.log(`  ${it}`);
};

const tierCounts = {};
for (const r of rows) {
  const t = r.labInfo?.verify ?? "no-lab";
  tierCounts[t] = (tierCounts[t] ?? 0) + 1;
}

console.log(`Scanned ${rows.length} chapters.`);
console.log("Lab tiers:", JSON.stringify(tierCounts));
console.log(`Route-map stops present: ${rows.filter((r) => r.hasStops).length}/${rows.length}`);
console.log(`Chapters with >=1 mechanism anim: ${rows.filter((r) => r.animCount > 0).length}/${rows.length}`);
show("Zero mechanism animations (no anim component at all)", list((r) => !r.animCount));
show("No route map (no *Stop N of M.*)", list((r) => !r.hasStops));
show("No Scene (mechanism anims may exist)", list((r) => !r.counts.Scene));
show("Missing ExecTimeline", list((r) => !r.counts.ExecTimeline));
show("Missing Lab", list((r) => !r.labInfo));
show("self-check without expect", list((r) => r.flags.includes("selfcheck-no-expect")));
show("Long Go block without CodeWalk (>90 lines)", rows.filter((r) => r.counts.CodeWalk === 0 && r.longestGo > 90).map((r) => r.ch.path));
show("No Define and no ELI5", list((r) => r.flags.includes("no-Define/ELI5")));
console.log("\nFull table: audit/structure-inventory.md");
