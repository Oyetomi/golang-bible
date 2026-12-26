"use client";

import { useEffect, useState } from "react";
import { getDefaultProfile, getProfile, type PlayerProfile } from "@/lib/gamification";

/** The reader's saved progress. It is the empty profile until the page has
 *  mounted, because it lives in localStorage. */
export function useProfile(): PlayerProfile {
  const [profile, setProfile] = useState<PlayerProfile>(getDefaultProfile);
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

/** True while the reader is writing somewhere, so single-key shortcuts stay quiet. */
export function isTyping(e: KeyboardEvent) {
  const t = e.target as HTMLElement | null;
  return !!t && (["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName) || t.isContentEditable);
}
