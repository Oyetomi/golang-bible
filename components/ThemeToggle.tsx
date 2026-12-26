"use client";

import { useEffect, useState } from "react";
import { Icon } from "@/components/ui/Icon";

type Theme = "light" | "dark";

/* Dark is the default; the reader's choice is stored in localStorage
   "gb-theme". The inline script in app/layout.tsx applies a stored "light"
   before first paint. */
export function ThemeToggle() {
  const [theme, setTheme] = useState<Theme>("dark");

  useEffect(() => {
    // Set it again: after an error React can redraw <html> with the default.
    const stored: Theme = localStorage.getItem("gb-theme") === "light" ? "light" : "dark";
    document.documentElement.dataset.theme = stored;
    setTheme(stored);
  }, []);

  const flip = () => {
    const next: Theme = theme === "dark" ? "light" : "dark";
    const root = document.documentElement;
    root.classList.add("theme-switching");
    root.dataset.theme = next;
    try {
      localStorage.setItem("gb-theme", next);
    } catch {}
    setTheme(next);
    window.setTimeout(() => root.classList.remove("theme-switching"), 320);
  };

  return (
    <button type="button" className="status-item" onClick={flip} title={theme === "dark" ? "Switch to light" : "Switch to dark"}>
      <Icon name={theme === "dark" ? "moon" : "sun"} size={14} />
      {theme === "dark" ? "Dark" : "Light"}
    </button>
  );
}
