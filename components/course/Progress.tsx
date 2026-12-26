"use client";

import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { getProfile, recordExercise, type PlayerProfile } from "@/lib/gamification";
import { progressKey, taskSolved } from "@/lib/progress-keys.mjs";

export type CourseTask = { id: string; label: string; kind: "check" | "exercise" | "lab"; points: number; legacyKey?: string };
const Context = createContext<{ slug: string; tasks: CourseTask[] }>({ slug: "", tasks: [] });

export function ChapterProgress({ slug, tasks, children }: { slug: string; tasks: CourseTask[]; children: ReactNode }) {
  return <Context.Provider value={{ slug, tasks }}>{children}</Context.Provider>;
}
export function useChapterProgress() { return useContext(Context); }
export function useTaskKey(kind: CourseTask["kind"], label: string, code = "") {
  return progressKey(useContext(Context).slug, kind, label, code);
}
export function usePlayerProfile() {
  const [profile, setProfile] = useState<PlayerProfile | null>(null);
  useEffect(() => {
    const sync = () => setProfile(getProfile());
    sync();
    window.addEventListener("gb:gamification", sync);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener("gb:gamification", sync);
      window.removeEventListener("storage", sync);
    };
  }, []);
  return profile;
}
export function ExerciseCompletion({ title }: { title: string }) {
  const id = useTaskKey("exercise", title);
  const profile = usePlayerProfile();
  const task = useChapterProgress().tasks.find((t) => t.id === id);
  const done = task ? taskSolved(task, profile) : profile?.solvedExercises.includes(id);
  return (
    <div className="exercise-evidence">
      <button type="button" disabled={!!done} onClick={() => recordExercise(id)}>
        {done ? "Practice recorded" : "I implemented it and ran my tests"}
      </button>
      <small>Self-reported practice. Reading the solution does not complete the exercise.</small>
    </div>
  );
}
