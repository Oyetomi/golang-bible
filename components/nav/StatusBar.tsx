"use client";

import { useEffect, useState } from "react";
import { calculateLevelInfo, toggleSound } from "@/lib/gamification";
import { playClick } from "@/lib/sound";
import { eraForLevel, nextEra } from "@/lib/stickers";
import { isTyping, useProfile } from "@/lib/use-profile";
import { BadgesModal } from "@/components/gamification/BadgesModal";
import { Shortcuts } from "@/components/nav/Shortcuts";
import { DojoStatus } from "@/components/dojo/DojoStatus";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Icon } from "@/components/ui/Icon";

type XpToast = { id: number; amount: number; reason: string };

/* The line at the bottom of the window: how you're doing on the left, how the
   book looks and sounds on the right. */
export function StatusBar() {
  const profile = useProfile();
  const [stickers, setStickers] = useState(false);
  const [toasts, setToasts] = useState<XpToast[]>([]);

  useEffect(() => {
    const onXp = (e: Event) => {
      const { amount = 0, reason = "" } = (e as CustomEvent<{ amount: number; reason: string }>).detail ?? {};
      if (amount <= 0) return;
      const id = Date.now() + Math.random();
      setToasts((t) => [...t.slice(-3), { id, amount, reason }]);
      setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), 2200);
    };
    const open = () => setStickers(true);
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === "b" && !e.metaKey && !e.ctrlKey && !e.altKey && !isTyping(e)) open();
    };
    window.addEventListener("gb:xp-gain", onXp);
    // The sidebar and the home page open the same book.
    window.addEventListener("gb:open-stickers", open);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("gb:xp-gain", onXp);
      window.removeEventListener("gb:open-stickers", open);
      window.removeEventListener("keydown", onKey);
    };
  }, []);

  const info = calculateLevelInfo(profile.xp);
  const era = eraForLevel(info.level);
  const upcoming = nextEra(info.level);
  const got = Object.keys(profile.unlockedBadges || {}).length;

  return (
    <>
      <footer className="statusbar">
        <DojoStatus />
        <span
          className="status-item"
          title={`${profile.xp.toLocaleString("en-US")} XP in total. ${era.release} (${era.year}): ${era.note}${upcoming ? ` Next: ${upcoming.name} at level ${upcoming.minLevel}.` : ""}`}
        >
          Level {info.level} <strong>{era.name}</strong>
          <span className="meter" aria-hidden="true">
            <span style={{ width: `${info.progressPct}%` }} />
          </span>
          <span className="num">{info.isMaxLevel ? "Top level" : `${info.currentXP}/${info.xpNeededForNext} XP`}</span>
        </span>
        <span className="status-item" title="Days in a row that you've learned something">
          <Icon name="flame" size={14} />
          <span className="num">{profile.streak}</span> {profile.streak === 1 ? "day" : "days"} in a row
        </span>
        <button type="button" className="status-item" onClick={() => setStickers(true)}>
          <Icon name="sticker" size={14} />
          <span className="num">{got}/20</span> stickers
        </button>

        <div className="xp-toasts" aria-live="polite">
          {toasts.map((t) => (
            <span key={t.id} className="xp-toast">
              <strong>+{t.amount} XP</strong> {t.reason}
            </span>
          ))}
        </div>

        <span className="status-gap" />
        <button
          type="button"
          className="status-item"
          onClick={() => {
            toggleSound();
            playClick();
          }}
          aria-pressed={profile.soundEnabled}
        >
          <Icon name={profile.soundEnabled ? "sound" : "mute"} size={14} />
          {profile.soundEnabled ? "Sound on" : "Sound off"}
        </button>
        <ThemeToggle />
        <Shortcuts />
      </footer>
      <BadgesModal isOpen={stickers} onClose={() => setStickers(false)} profile={profile} />
    </>
  );
}
