"use client";

import React, { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { recordCodeRun } from "@/lib/gamification";
import { playClick, playSuccess } from "@/lib/sound";
import { Gopher } from "@/components/course/Gopher";
import { formatGo } from "@/lib/gofmt";
import { highlightGo } from "@/lib/highlight";
import { useMounted } from "@/lib/use-mounted";

/* The run shortcut differs by platform, so the hint resolves after mount —
   the server render keeps the mac label and the client corrects it. */
export function KbdHint() {
  const [isMac, setIsMac] = useState(true);

  useEffect(() => {
    setIsMac(/mac|iphone|ipad|ipod/i.test(navigator.userAgent));
  }, []);

  return (
    <span className="ply-kbd-hint">
      {isMac ? "\u2318" : "Ctrl+"}Enter to run
    </span>
  );
}

interface StepInsight {
  title: string;
  desc: string;
  tag: string;
}

function analyzeSnippet(code: string): StepInsight[] {
  const steps: StepInsight[] = [{
    title: "Find the entry point", tag: "Read",
    desc: "Locate main, then follow its calls. Before running, predict the output and which operations can block.",
  }];
  if (/\bdefer\b/.test(code)) steps.push({ title: "Inspect deferred calls", tag: "Defer", desc: "A deferred call runs when its surrounding function returns. Several defers in that call execute in reverse registration order." });
  if (/\bgo\s+(?:func|[a-zA-Z_])/.test(code)) steps.push({ title: "Account for every goroutine", tag: "Concurrency", desc: "The go statement starts concurrent work. Find what waits for it and what lets it stop. Starting a goroutine does not wait for its result." });
  if (code.includes("<-")) steps.push({ title: "Match channel operations", tag: "Channels", desc: "For each send or receive, find its partner or available buffer space. A channel operation can block; channels do not automatically protect other shared data." });
  steps.push({ title: "Check the observation", tag: "Run", desc: "Compare the real sandbox output with your prediction. An error, panic, or blocked program needs its own explanation; this checklist does not observe execution." });
  return steps;
}

/* Client island for a <GoPlayground>. The code is rendered (and highlighted) by
   the server as a fenced ```go block; this adds:
   - a real Run button + output via Codapi (<codapi-snippet> reads the code from
     the element matched by `selector` and runs it on Codapi's Go sandbox).
   - a Reset to Starter button to restore original code snippet.
   - a What Happened? / Step-by-Step explainer toggle for beginner clarity.
   - a Copy button that reads the element's text.
   - an Expand button that opens a full-screen overlay of the code, for reading.
   - Gamification & Sound integration (+10 XP on run, success chime on clean output).
   The Codapi script is loaded once in app/layout.tsx. */
export function PlaygroundRunner({ selector }: { selector: string }) {
  const [copied, setCopied] = useState(false);
  const [resetDone, setResetDone] = useState(false);
  const [showExplainer, setShowExplainer] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [twoCol, setTwoCol] = useState(true);
  const [fontRem, setFontRem] = useState(1.02);
  const [codeHTML, setCodeHTML] = useState("");
  const [snippetCode, setSnippetCode] = useState("");
  const [gofmtToast, setGofmtToast] = useState(false);
  const [formatError, setFormatError] = useState("");
  const [runtimeError, setRuntimeError] = useState("");

  const starterCodeRef = useRef<string>("");
  const starterHTMLRef = useRef<string>("");
  const snippetRef = useRef<HTMLElement | null>(null);
  const mounted = useMounted();

  const FONT_MIN = 0.7;
  const FONT_MAX = 2.4;
  const bumpFont = (d: number) =>
    setFontRem((f) => Math.min(FONT_MAX, Math.max(FONT_MIN, Math.round((f + d) * 100) / 100)));

  const readEl = () => (typeof document !== "undefined" ? document.querySelector(selector) : null);

  const clearErrors = () => {
    setRuntimeError("");
    const el = readEl();
    if (!el) return;
    el.querySelectorAll(".gb-line-error").forEach((node) => {
      node.classList.remove("gb-line-error");
    });
    el.querySelectorAll(".gb-inline-diagnostic").forEach((node) => {
      node.remove();
    });
  };

  const renderErrors = (stderr: string) => {
    clearErrors();
    setRuntimeError(stderr);
    const el = readEl();
    if (!el) return;

    const regex = /(?:(?:\.\/)?[\w\-./\\]+\.go|main|prog):(\d+)(?::(\d+))?:\s*(.+)/g;
    let match: RegExpExecArray | null;
    const lineElements = Array.from(el.querySelectorAll("[data-line]"));

    while ((match = regex.exec(stderr)) !== null) {
      const lineNum = parseInt(match[1], 10);
      const colNum = match[2] ? parseInt(match[2], 10) : 1;
      const msg = match[3];

      const targetLine = lineElements[lineNum - 1] as HTMLElement | undefined;
      if (targetLine) {
        targetLine.classList.add("gb-line-error");


      }
    }
  };

  const handleGofmt = async () => {
    const el = readEl();
    if (!el) return;
    const currentText = (el.textContent ?? "").replace(/\n+$/, "");
    const { formatted, error } = await formatGo(currentText);
    if (error) { setFormatError(error); return; }
    if ((el.textContent ?? "").replace(/\n+$/, "") !== currentText) { setFormatError("Code changed while formatting. Please format again."); return; }
    setFormatError("");
    const codeEl = el.querySelector("code") || el;
    codeEl.innerHTML = highlightGo(formatted);
    setSnippetCode(formatted);
    clearErrors();
    playClick();
    setGofmtToast(true);
    setTimeout(() => setGofmtToast(false), 1400);
  };

  // Capture original starter code & html on mount
  useEffect(() => {
    const el = readEl();
    if (el) {
      const codeText = (el.textContent ?? "").replace(/\n+$/, "");
      starterCodeRef.current = codeText;
      starterHTMLRef.current = el.innerHTML;
      setSnippetCode(codeText);
    }
  }, [selector]);

  // Hook into Codapi run and result events
  useEffect(() => {
    const host = snippetRef.current;
    if (!host) return;

    const onRun = () => {
      clearErrors();
      playClick();
      recordCodeRun();
    };

    const onResult = (e: Event) => {
      const d = (e as CustomEvent).detail as
        | { ok?: boolean; stdout?: string; stderr?: string }
        | undefined;
      const stderr = d?.stderr ?? "";
      const stdout = (d?.stdout ?? "").toLowerCase();
      const isOk = d?.ok !== false && !stderr;

      if (!isOk && stderr) {
        renderErrors(stderr);
      } else {
        clearErrors();
      }

      const containsSuccess =
        stdout.includes("pass") ||
        stdout.includes("success") ||
        stdout.includes("ok") ||
        stdout.includes("correct") ||
        stdout.includes("hello") ||
        stdout.includes("✓");

      if (isOk && containsSuccess) {
        playSuccess();
      }
    };

    host.addEventListener("execute", onRun);
    host.addEventListener("result", onResult as EventListener);

    return () => {
      host.removeEventListener("execute", onRun);
      host.removeEventListener("result", onResult as EventListener);
    };
  }, [selector, mounted]);

  // Keyboard shortcuts: Cmd+Enter (Run) & Cmd+S (gofmt)
  useEffect(() => {
    const el = readEl();
    if (!el) return;
    const container = el.closest(".ply");
    if (!container) return;

    const onKey = (e: KeyboardEvent) => {
      const isInside = container.contains(document.activeElement) || container.matches(":hover");
      if (!isInside) return;

      if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
        e.preventDefault();
        const host = snippetRef.current;
        const btn = (host?.shadowRoot?.querySelector("button") || host?.querySelector("button")) as HTMLButtonElement | null;
        if (btn) btn.click();
      } else if ((e.metaKey || e.ctrlKey) && (e.key === "s" || e.key === "S")) {
        e.preventDefault();
        handleGofmt();
      }
    };

    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [selector]);

  const copy = async () => {
    const text = (readEl()?.textContent ?? "").replace(/\n+$/, "");
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* clipboard blocked — no-op */
    }
  };

  const handleResetToStarter = () => {
    const el = readEl();
    if (el && starterHTMLRef.current) {
      el.innerHTML = starterHTMLRef.current;
      setSnippetCode(starterCodeRef.current);

      // Clean up any stale Codapi output element attached to this container
      const container = el.closest(".ply");
      const out = container?.querySelector(".codapi-output");
      if (out) out.remove();

      playClick();
      setResetDone(true);
      setTimeout(() => setResetDone(false), 1600);
    }
  };

  const expand = () => {
    // Grab the server-highlighted <pre> so the overlay keeps Shiki colors.
    setCodeHTML(readEl()?.outerHTML ?? "");
    setExpanded(true);
  };

  // Esc to close + lock body scroll while the overlay is open.
  useEffect(() => {
    if (!expanded) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setExpanded(false);
    };
    document.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prev;
    };
  }, [expanded]);

  const insights = useMemo(() => analyzeSnippet(snippetCode), [snippetCode]);

  return (
    <div className="ply-run">
      {runtimeError && <p className="format-error" role="alert">{runtimeError}</p>}
      {formatError && <p className="format-error" role="status">Formatting left your code unchanged: {formatError}</p>}
      {mounted && React.createElement("codapi-snippet", {
        ref: snippetRef,
        sandbox: "go",
        selector,
      })}
      {gofmtToast && (
        <div className="gb-gofmt-toast">
          gofmt applied
        </div>
      )}
      <div className="ply-actions">
        <button
          className={`ply-iconbtn ply-explain-toggle ${showExplainer ? "active" : ""}`}
          onClick={() => {
            playClick();
            setShowExplainer((v) => !v);
          }}
          type="button"
          aria-expanded={showExplainer}
          title="Concepts to inspect in this source"
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" style={{ display: "inline-block", verticalAlign: "middle", marginRight: "5px" }}>
            <circle cx="12" cy="12" r="10" />
            <path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3" />
            <line x1="12" y1="17" x2="12.01" y2="17" />
          </svg>
          {showExplainer ? "Hide checklist" : "Reading checklist"}
        </button>

        <button
          className="ply-iconbtn ply-reset-btn"
          onClick={handleResetToStarter}
          type="button"
          title="Reset code to original starter state"
        >
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" style={{ display: "inline-block", verticalAlign: "middle", marginRight: "4px" }}>
            <path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" />
            <path d="M3 3v5h5" />
          </svg>
          {resetDone ? "Reset" : "Reset"}
        </button>

        <button
          className="ply-iconbtn ply-format-btn"
          onClick={handleGofmt}
          type="button"
          title="Format with gofmt (⌘S / Ctrl+S)"
        >
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" style={{ display: "inline-block", verticalAlign: "middle", marginRight: "4px" }}>
            <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2" />
          </svg>
          Format
        </button>

        <button
          className="ply-iconbtn"
          onClick={expand}
          type="button"
          aria-label="Expand code to full screen"
          title="Expand"
        >
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" style={{ display: "inline-block", verticalAlign: "middle", marginRight: "4px" }}>
            <path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7" />
          </svg>
          Expand
        </button>

        <button className="ply-copy" onClick={copy} type="button">
          {copied ? (
            <>
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" style={{ display: "inline-block", verticalAlign: "middle", marginRight: "4px" }}>
                <polyline points="20 6 9 17 4 12" />
              </svg>
              Copied
            </>
          ) : (
            <>
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" style={{ display: "inline-block", verticalAlign: "middle", marginRight: "4px" }}>
                <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
                <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
              </svg>
              Copy
            </>
          )}
        </button>
      </div>

      {/* What Happened? / Step-by-Step Beginner Explainer */}
      {showExplainer && (
        <div className="ply-explainer-panel" role="region" aria-label="Step-by-Step Code Execution Breakdown">
          <div className="ply-explainer-head">
            <div className="ply-explainer-title-group">
              <span className="ply-explainer-gopher">
                <Gopher pose="happy" role="scientist" size={32} title="Explainer Gopher" />
              </span>
              <div>
                <span className="ply-explainer-kicker">Reading checklist</span>
                <h4 className="ply-explainer-title">Read, predict, run, explain</h4>
              </div>
            </div>
            <button
              className="ply-explainer-close"
              onClick={() => setShowExplainer(false)}
              aria-label="Close explainer"
            >
              ✕
            </button>
          </div>

          <p className="ply-explainer-lead">
            Use these questions to read the source. Topics are suggested from its text; this is a conceptual checklist, not a measured execution trace.
          </p>

          <ol className="ply-explainer-steps">
            {insights.map((step, idx) => (
              <li key={idx} className="ply-explainer-step">
                <div className="ply-step-badge">
                  <span className="ply-step-num">{idx + 1}</span>
                  <span className="ply-step-tag">{step.tag}</span>
                </div>
                <div className="ply-step-body">
                  <strong className="ply-step-heading">{step.title.replace(/^\d+\.\s*/, "")}</strong>
                  <p className="ply-step-desc">{step.desc}</p>
                </div>
              </li>
            ))}
          </ol>
        </div>
      )}

      {expanded &&
        typeof document !== "undefined" &&
        createPortal(
          <div
            className="ply-modal-backdrop"
            onClick={() => setExpanded(false)}
            role="dialog"
            aria-modal="true"
            aria-label="Go code, full screen"
          >
            <div
              className="ply-modal"
              onClick={(e) => e.stopPropagation()}
            >
              <div className="ply-modal-bar">
                <span className="ply-go">▶ Go Playground</span>
                <button
                  className="ply-modal-toggle"
                  onClick={() => setTwoCol((v) => !v)}
                  type="button"
                  aria-pressed={twoCol}
                >
                  {twoCol ? "1 column" : "2 columns"}
                </button>
                <div className="ply-modal-font" role="group" aria-label="Font size">
                  <button
                    className="ply-modal-fontbtn"
                    onClick={() => bumpFont(-0.12)}
                    disabled={fontRem <= FONT_MIN}
                    type="button"
                    aria-label="Decrease font size"
                    title="Smaller"
                  >
                    A−
                  </button>
                  <button
                    className="ply-modal-fontbtn"
                    onClick={() => bumpFont(0.12)}
                    disabled={fontRem >= FONT_MAX}
                    type="button"
                    aria-label="Increase font size"
                    title="Larger"
                  >
                    A+
                  </button>
                </div>
                <button
                  className="ply-modal-close"
                  onClick={() => setExpanded(false)}
                  type="button"
                  aria-label="Close full screen (Esc)"
                >
                  ✕ Close
                </button>
              </div>
              <div
                className={"ply-modal-code" + (twoCol ? " twocol" : "")}
                style={{ fontSize: `${fontRem}rem` }}
                dangerouslySetInnerHTML={{ __html: codeHTML }}
              />
            </div>
          </div>,
          document.body
        )}
    </div>
  );
}
