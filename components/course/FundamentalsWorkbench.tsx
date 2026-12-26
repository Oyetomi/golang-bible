"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { FUNDAMENTALS_LESSONS, fundamentalsTrace } from "@/lib/fundamentals-model.mjs";

type Lesson = keyof typeof FUNDAMENTALS_LESSONS;

export function FundamentalsWorkbench({ lesson }: { lesson: Lesson }) {
  const meta = FUNDAMENTALS_LESSONS[lesson];
  const [choice, setChoice] = useState(meta.choices[0].id);
  const [step, setStep] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [delay, setDelay] = useState(2400);
  const [copyStatus, setCopyStatus] = useState("");
  const codeRef = useRef<HTMLPreElement>(null);
  const trace = useMemo(() => fundamentalsTrace(lesson, choice), [lesson, choice]);
  const frame = trace.frames[step];
  const last = step === trace.frames.length - 1;

  useEffect(() => {
    if (!playing) return;
    if (last) { setPlaying(false); return; }
    const timer = setTimeout(() => setStep((current) => Math.min(current + 1, trace.frames.length - 1)), delay);
    return () => clearTimeout(timer);
  }, [playing, step, last, delay, trace.frames.length]);

  useEffect(() => {
    const panel = codeRef.current;
    const active = panel?.querySelector<HTMLElement>('[aria-current="step"]');
    if (!panel || !active) return;
    const offset = active.offsetTop - panel.offsetTop;
    if (offset < panel.scrollTop || offset + active.offsetHeight > panel.scrollTop + panel.clientHeight) {
      panel.scrollTop = Math.max(0, offset - panel.clientHeight / 2);
    }
  }, [frame.line, choice]);

  function reset(nextChoice = choice) {
    setPlaying(false);
    setStep(0);
    setChoice(nextChoice);
    setCopyStatus("");
    if (codeRef.current) codeRef.current.scrollTop = 0;
  }

  return (
    <figure className="fundamentals-workbench" aria-label={meta.title}>
      <p className="practice-kicker">Chapter 1 · code and state together</p>
      <h3>{meta.title}</h3>
      <p>{meta.question}</p>
      {meta.choices.length > 1 && <div className="practice-controls" role="group" aria-label={`${lesson} scenario`}>
        {meta.choices.map((option) => <button type="button" key={option.id} aria-pressed={choice === option.id} onClick={() => reset(option.id)}>{option.label}</button>)}
      </div>}
      <div className="fundamentals-controls">
        <button type="button" disabled={step === 0} onClick={() => { setPlaying(false); setStep((current) => current - 1); }}>Back</button>
        <button type="button" disabled={last} onClick={() => { setPlaying(false); setStep((current) => current + 1); }}>Next step →</button>
        <button type="button" disabled={last && !playing} onClick={() => setPlaying(!playing)}>{playing ? "Pause" : "Play slowly"}</button>
        <button type="button" onClick={() => reset()}>Reset</button>
        <button type="button" onClick={async () => { try { await navigator.clipboard.writeText(trace.code); setCopyStatus("Copied. Save as main.go and run go run main.go."); } catch { setCopyStatus("Copy is unavailable. Select the source text to copy it manually."); } }}>Copy program</button>
        <label>Speed <select value={delay} onChange={(event) => setDelay(Number(event.target.value))}><option value={3600}>Slower</option><option value={2400}>Normal</option><option value={1200}>Faster</option></select></label>
        <span>Step {step} of {trace.frames.length - 1}</span>
      </div>
      <div className="fundamentals-layout">
        <div className="fundamentals-source">
          <div className="fundamentals-panel-label">Go source · current statement or loop action</div>
          <pre ref={codeRef} className="model-code" data-language="go"><code>{trace.code.trimEnd().split("\n").map((line, index) => <span className="fundamentals-line" key={index} aria-current={frame.line === index + 1 ? "step" : undefined}><span className="fundamentals-line-number" aria-hidden="true">{index + 1}</span><span>{line || " "}</span></span>)}</code></pre>
        </div>
        <div className="fundamentals-state">
          <div className="fundamentals-panel-label">Values at this step</div>
          <div className="fundamentals-bindings">
            {frame.bindings.length === 0 ? <p>No variables have received values yet.</p> : frame.bindings.map((item) => <div className="fundamentals-binding" key={item.id}><span>{item.scope}</span><code>{item.name}</code><strong key={item.value}>{item.value}</strong></div>)}
          </div>
          {"prices" in trace && trace.prices && <div className="fundamentals-cart" aria-label="Cart literal in source">
            {trace.prices.length === 0 ? <span>Empty cart · no valid indexes</span> : trace.prices.map((price: number, index: number) => <div key={index} className={frame.activeIndex === index ? "is-current" : ""}><small>index {index}</small><strong>{price}</strong></div>)}
          </div>}
          <div className="fundamentals-panel-label">Expected program output so far</div>
          <pre className="fundamentals-output">{frame.output.length ? frame.output.join("\n") : "(nothing printed yet)"}</pre>
        </div>
      </div>
      {copyStatus && <p className="practice-note" role="status">{copyStatus}</p>}
      <div className={`fundamentals-explanation ${frame.failed ? "is-failed" : ""}`} aria-live="polite" aria-atomic="true">
        <strong>{frame.phase}</strong>
        {frame.transfer && <div className="fundamentals-transfer" key={`${choice}-${step}`}>
          <span>{frame.transfer.split("→")[0]}</span>
          <span className="fundamentals-flow-track" aria-hidden="true">→</span>
          <span>{frame.transfer.split("→").slice(1).join("→")}</span>
        </div>}
        <p>{frame.note}</p>
      </div>
      <figcaption>Teaching model for the displayed code, not a live Go execution. Press Next step to inspect each action, or Play slowly to animate. Reset or switch scenarios to predict again. {frame.failed && "Panic diagnostics are explained here; the output panel shows only ordinary printed output."}</figcaption>
    </figure>
  );
}
