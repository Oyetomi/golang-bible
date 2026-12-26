"use client";

import Link from "next/link";
import { Fragment, useEffect, useState } from "react";
import type { Part } from "@/lib/manifest";
import type { CourseTask } from "@/components/course/Progress";
import { taskSolved } from "@/lib/progress-keys.mjs";
import { useProfile } from "@/lib/use-profile";
import { SHOW_PART } from "./HomeDesk";

export type Lesson = {
  slug: string;
  title: string;
  href: string;
  order: number;
  kind: "Build" | "Workshop" | "Sidequest" | null;
  module?: string;
  minutes: number;
  tasks: CourseTask[];
};
export type CourseGroup = { part: Part; label: string; title: string; subtitle: string; lessons: Lesson[] };

/* Every chapter, one part at a time. All parts are in the page's HTML, so
   search engines and find-in-page still see the whole course. */
export function CourseTable({ groups }: { groups: CourseGroup[] }) {
  const profile = useProfile();
  const done = new Set(profile.completedChapters);
  const [part, setPart] = useState<Part>(groups[0].part);

  useEffect(() => {
    const pick = (wanted: string | null) => {
      const g = groups.find((x) => String(x.part) === wanted);
      if (g) setPart(g.part);
    };
    pick(new URLSearchParams(window.location.search).get("part") ?? localStorage.getItem("gb-part"));
    const show = (e: Event) => pick(String((e as CustomEvent<Part>).detail));
    window.addEventListener(SHOW_PART, show);
    return () => window.removeEventListener(SHOW_PART, show);
  }, [groups]);

  const choose = (p: Part) => {
    setPart(p);
    localStorage.setItem("gb-part", String(p));
  };

  return (
    <section id="course" className="course">
      <div className="course-head">
        <h2>The course</h2>
        <div className="segmented" role="tablist" aria-label="Part of the course">
          {groups.map((g) => (
            <button key={g.part} type="button" role="tab" id={`tab-${g.part}`} aria-controls={`part-${g.part}`} aria-selected={part === g.part} onClick={() => choose(g.part)}>
              {g.label}
            </button>
          ))}
        </div>
      </div>
      {groups.map((g) => {
        const next = g.lessons.find((l) => !done.has(l.slug))?.slug;
        const minutes = g.lessons.reduce((sum, l) => sum + l.minutes, 0);
        return (
          <div key={g.part} role="tabpanel" id={`part-${g.part}`} aria-labelledby={`tab-${g.part}`} hidden={part !== g.part}>
            <p className="course-sub">
              <strong>{g.title}.</strong> {g.subtitle}. {g.lessons.length} chapters, about {Math.round(minutes / 60)} hours.
            </p>
            <table className="grid">
              <thead>
                <tr>
                  <th className="col-n">#</th>
                  <th>Chapter</th>
                  <th className="col-tasks">Challenges solved</th>
                  <th className="col-min">Reading time</th>
                </tr>
              </thead>
              <tbody>
                {g.lessons.map((l, i) => {
                  const isDone = done.has(l.slug);
                  const solved = l.tasks.filter((t) => taskSolved(t, profile)).length;
                  const state = isDone ? "Read" : l.slug === next ? "Next" : "Not read yet";
                  return (
                    <Fragment key={l.slug}>
                      {l.module && l.module !== g.lessons[i - 1]?.module && (
                        <tr className="grid-module">
                          <th colSpan={4} scope="colgroup">{l.module}</th>
                        </tr>
                      )}
                      <tr className={isDone ? "is-done" : l.slug === next ? "is-next" : ""}>
                        <td className="col-n num">{l.order}</td>
                        <td>
                          <Link href={l.href} prefetch={false}>
                            <span className="dot" title={state} />
                            {l.title}
                          </Link>
                          {l.kind && <span className="tag">{l.kind}</span>}
                        </td>
                        <td className="col-tasks">
                          {l.tasks.length > 0 && (
                            <span>
                              <span className="meter" aria-hidden="true">
                                <span style={{ width: `${(solved / l.tasks.length) * 100}%` }} />
                              </span>
                              <span className="num">
                                {solved}/{l.tasks.length}
                              </span>
                            </span>
                          )}
                        </td>
                        <td className="col-min num">{l.minutes} min</td>
                      </tr>
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>
        );
      })}
    </section>
  );
}
