"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import type { Part } from "@/lib/manifest";
import { calculateLevelInfo, getAllBadgesWithProgress } from "@/lib/gamification";
import { eraForLevel, STICKERS } from "@/lib/stickers";
import { armScrollRestore, getRibbon, type RibbonMark } from "@/lib/reading";
import { taskSolved } from "@/lib/progress-keys.mjs";
import { useProfile } from "@/lib/use-profile";
import { Icon } from "@/components/ui/Icon";
import type { CourseGroup } from "./CourseTable";

export const SHOW_PART = "gb:show-part";

/* The top of the home page: what to do next, how far you are in each part, and
   your numbers. It all reads localStorage, so the server sends the state of a
   new reader and the page fills in yours after it has mounted. */
export function HomeDesk({ groups, exercises }: { groups: CourseGroup[]; exercises: number }) {
  const router = useRouter();
  const profile = useProfile();
  const [ribbon, setRibbon] = useState<RibbonMark | null>(null);

  useEffect(() => {
    const sync = () => setRibbon(getRibbon());
    sync();
    window.addEventListener("gb:ribbon", sync);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener("gb:ribbon", sync);
      window.removeEventListener("storage", sync);
    };
  }, []);

  const lessons = groups.flatMap((g) => g.lessons.map((l) => ({ ...l, group: g })));
  const done = new Set(profile.completedChapters);
  const read = lessons.filter((l) => done.has(l.slug)).length;
  // The one after the last chapter you finished.
  const last = lessons.findLastIndex((l) => done.has(l.slug));
  const up = lessons.find((l, i) => i > last && !done.has(l.slug)) ?? lessons[0];
  const tasks = lessons.flatMap((l) => l.tasks);
  const solved = tasks.filter((t) => taskSolved(t, profile)).length;
  const info = calculateLevelInfo(profile.xp);
  const aim = getAllBadgesWithProgress(profile)
    .filter((b) => !b.unlocked)
    .sort((a, b) => b.currentProgress / b.maxProgress - a.currentProgress / a.maxProgress)[0];
  const pct = ribbon ? Math.round((ribbon.pct || 0) * 100) : 0;

  return (
    <>
      <div className="desk">
        <section>
          <h2>Up next</h2>
          <div className="panel rows">
            {ribbon ? (
              <div className="row">
                <Icon name="bookmark" size={18} />
                <div>
                  <strong>Continue with {ribbon.title}</strong>
                  <span>You stopped {pct}% of the way through.</span>
                </div>
                <button
                  type="button"
                  className="btn btn-gold"
                  onClick={() => {
                    armScrollRestore(ribbon.href, ribbon.scrollY, ribbon.pct);
                    router.push(ribbon.href);
                  }}
                >
                  Continue <Icon name="arrow" size={14} />
                </button>
              </div>
            ) : (
              <div className="row">
                <Icon name="glossary" size={18} />
                <div>
                  <strong>{read ? up.title : `Start with ${up.title}`}</strong>
                  <span>
                    {up.group.label}, chapter {up.order}. About {up.minutes} minutes.
                  </span>
                </div>
                <Link className="btn btn-gold" href={up.href}>
                  {read ? "Read" : "Start"} <Icon name="arrow" size={14} />
                </Link>
              </div>
            )}
            <Link className="row" href="/practice">
              <Icon name="practice" size={18} />
              <div>
                <strong>Fix a small program on your own computer</strong>
                <span>{exercises} exercises, from a one-line greeting to real workshops.</span>
              </div>
              <span className="row-go">
                Practice <Icon name="arrow" size={14} />
              </span>
            </Link>
            <button type="button" className="row" onClick={() => window.dispatchEvent(new CustomEvent("gb:open-stickers"))}>
              <Icon name="sticker" size={18} />
              <div>
                <strong>{aim ? `Next sticker: ${aim.title}` : "You have every sticker"}</strong>
                <span>{aim ? `${STICKERS[aim.id].hint}.` : "Nothing left to collect."}</span>
              </div>
              <span className="row-go">
                Sticker book <Icon name="arrow" size={14} />
              </span>
            </button>
          </div>
        </section>

        <section>
          <h2>Your progress</h2>
          <div className="panel rows">
            {groups.map((g) => {
              const n = g.lessons.filter((l) => done.has(l.slug)).length;
              return (
                <button key={g.part} type="button" className="part-row" onClick={() => showPart(g.part)}>
                  <span>
                    <strong>{g.label}</strong> {g.title}
                  </span>
                  <span className="meter" aria-hidden="true">
                    <span style={{ width: `${(n / g.lessons.length) * 100}%` }} />
                  </span>
                  <span className="num">
                    {n}/{g.lessons.length}
                  </span>
                </button>
              );
            })}
          </div>
        </section>
      </div>

      <dl className="stats">
        <Stat label="Chapters read" value={read} note={`of ${lessons.length}`} />
        <Stat label="Challenges solved" value={solved} note={`of ${tasks.length.toLocaleString("en-US")} checks and labs`} />
        <Stat label="Days in a row" value={profile.streak} note={profile.streak > 1 ? "Keep it going" : "Come back tomorrow for two"} />
        <Stat label="Level" value={info.level} note={`${eraForLevel(info.level).name}, ${info.isMaxLevel ? "the top level" : `${info.xpNeededForNext - info.currentXP} XP to the next`}`} />
      </dl>
    </>
  );
}

function Stat({ label, value, note }: { label: string; value: number; note: string }) {
  return (
    <div>
      <dt>{label}</dt>
      <dd>
        <strong>{value.toLocaleString("en-US")}</strong>
        {note}
      </dd>
    </div>
  );
}

function showPart(part: Part) {
  window.dispatchEvent(new CustomEvent(SHOW_PART, { detail: part }));
  document.getElementById("course")?.scrollIntoView({ behavior: "smooth", block: "start" });
}

