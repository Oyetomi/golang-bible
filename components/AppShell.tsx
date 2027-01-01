"use client";

import { useEffect, useState } from "react";
import { Sidebar } from "@/components/nav/Sidebar";
import { Search } from "@/components/Search";
import { StatusBar } from "@/components/nav/StatusBar";
import { Topbar } from "@/components/nav/Topbar";
import { GopherCompanion } from "@/components/gamification/GopherCompanion";
import { QuickScratchpad } from "@/components/course/QuickScratchpad";
import { DojoDock } from "@/components/dojo/DojoDock";
import { StickerToast } from "@/components/gamification/StickerToast";

/* The frame: sidebar, top bar, status bar. Closing the sidebar hands its width
   to the content column.
   State persists in localStorage; ⌘\ / Ctrl+\ toggles. */
export function AppShell({ children }: { children: React.ReactNode }) {
  const [collapsed, setCollapsed] = useState(false);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    setCollapsed(localStorage.getItem("gb-sidebar") === "collapsed");
    setReady(true);
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === "\\") {
        e.preventDefault();
        toggle();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const toggle = () =>
    setCollapsed((c) => {
      const next = !c;
      localStorage.setItem("gb-sidebar", next ? "collapsed" : "open");
      return next;
    });

  return (
    <div
      className={`layout ${collapsed ? "layout-collapsed" : ""}`}
      data-ready={ready ? "1" : "0"}
    >
      <Sidebar />
      <main className="content">
        <Topbar collapsed={collapsed} onToggle={toggle} />
        {children}
        <footer className="site-foot">
          Gopher mascot inspired by the Go gopher, designed by{" "}
          <a href="https://reneefrench.blogspot.com/" target="_blank" rel="noreferrer">
            Renée French
          </a>{" "}
          (CC BY 4.0).
        </footer>
      </main>
      <DojoDock />
      <StatusBar />
      <GopherCompanion />
      <StickerToast />
      <QuickScratchpad />
      <Search />
    </div>
  );
}
