"use client";

import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { isTyping } from "@/lib/use-profile";
import { Icon } from "@/components/ui/Icon";

/* The reading column scales as a whole: prose, lists, callouts, animation
   notes and code together. Setting only a font-size moved top-level
   paragraphs and nothing else, which read as a dead button. 15px is 1×. */
function applyReaderSize(px: number) {
  const root = document.documentElement.style;
  root.setProperty("--reader-font-size", `${px}px`);
  root.setProperty("--reader-zoom", String(px / 15));
}

export function ReaderBar({
  wordCount = 1800,
  animCount = 2,
}: {
  wordCount?: number;
  animCount?: number;
}) {
  const [mode, setMode] = useState<"deep" | "speed">("deep");
  const [fontSize, setFontSize] = useState<number>(15);
  const [isZen, setIsZen] = useState(false);
  const [open, setOpen] = useState(false);
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  const menu = useRef<HTMLDivElement | null>(null);

  // Speed mode estimate: ~3 min per visual + code. Deep dive: ~200 wpm
  const deepMinutes = Math.max(3, Math.round(wordCount / 180));
  const speedMinutes = Math.max(2, animCount * 1.5);

  // The top bar has a place for the chapter's own tools.
  useEffect(() => setSlot(document.getElementById("topbar-tools")), []);

  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => {
      if (!menu.current?.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    window.addEventListener("pointerdown", away);
    window.addEventListener("keydown", esc);
    return () => {
      window.removeEventListener("pointerdown", away);
      window.removeEventListener("keydown", esc);
    };
  }, [open]);

  useEffect(() => {
    // Load saved preferences
    const savedMode = localStorage.getItem("gb-mode") as "deep" | "speed" | null;
    if (savedMode) {
      setMode(savedMode);
      document.documentElement.setAttribute("data-reading-mode", savedMode);
    }

    const savedFont = localStorage.getItem("gb-font-size");
    if (savedFont) {
      const sz = Number(savedFont);
      setFontSize(sz);
      applyReaderSize(sz);
    }

    // Z turns focus mode on and off. S, for the scratchpad, is in QuickScratchpad.
    const handleKeyDown = (e: KeyboardEvent) => {
      if (isTyping(e)) return;

      if (e.key === "z" || e.key === "Z") {
        if (!e.metaKey && !e.ctrlKey && !e.altKey) {
          e.preventDefault();
          toggleZen();
        }
      }
    };

    window.addEventListener("keydown", handleKeyDown);
    return () => {
      window.removeEventListener("keydown", handleKeyDown);
      // The next page has its own reader bar, or none that could end focus mode.
      document.documentElement.setAttribute("data-zen", "false");
    };
  }, []);

  const setReadingMode = (next: "deep" | "speed") => {
    setMode(next);
    localStorage.setItem("gb-mode", next);
    document.documentElement.setAttribute("data-reading-mode", next);
  };

  const toggleZen = () => {
    setIsZen((prev) => {
      const next = !prev;
      document.documentElement.setAttribute("data-zen", next ? "true" : "false");
      return next;
    });
  };

  const changeFontSize = (delta: number) => {
    setFontSize((prev) => {
      const next = Math.min(20, Math.max(13.5, prev + delta));
      localStorage.setItem("gb-font-size", String(next));
      applyReaderSize(next);
      return next;
    });
  };

  const openScratchpad = () => {
    window.dispatchEvent(new CustomEvent("gb:open-scratchpad"));
  };

  if (!slot) return null;

  return createPortal(
    <>
      <span className="reader-time" title={`${Math.round(speedMinutes)} minutes if you only read the pictures and code`}>
        <span className="num">{deepMinutes}</span> min
      </span>
      <div className="menu-wrap" ref={menu}>
        <button type="button" className="btn btn-ghost" aria-expanded={open} aria-haspopup="true" onClick={() => setOpen((o) => !o)} title="Text size and reading mode">
          <Icon name="text" size={15} />
          Display
        </button>
        {open && (
          <div className="menu" aria-label="Display">
            <div className="menu-row">
              <span>Text size</span>
              <span className="stepper">
                <button type="button" onClick={() => changeFontSize(-1)} aria-label="Smaller text">−</button>
                <span className="num">{fontSize}</span>
                <button type="button" onClick={() => changeFontSize(1)} aria-label="Larger text">+</button>
              </span>
            </div>
            <div className="menu-row">
              <span>Show</span>
              <span className="segmented" role="radiogroup" aria-label="Reading mode">
                <button type="button" role="radio" aria-checked={mode === "deep"} onClick={() => setReadingMode("deep")}>Everything</button>
                <button type="button" role="radio" aria-checked={mode === "speed"} onClick={() => setReadingMode("speed")} title="Dims the text, so pictures, code and checks stand out">Pictures first</button>
              </span>
            </div>
            <button
              type="button"
              className="menu-row menu-action"
              onClick={() => {
                toggleZen();
                setOpen(false);
              }}
            >
              {isZen ? "Leave focus mode" : "Focus mode"} <kbd className="kbd">Z</kbd>
            </button>
          </div>
        )}
      </div>
      <button type="button" className="btn btn-ghost" onClick={openScratchpad} title="Write and run Go here (S)">
        <Icon name="code" size={15} />
        Scratchpad
      </button>
    </>,
    slot,
  );
}
