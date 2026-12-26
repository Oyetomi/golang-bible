"use client";

import { useState } from "react";
import { createRace, stepRace } from "@/lib/concurrency-model.mjs";

export function ConcurrencyWorkbench() {
  const [state, setState] = useState(() => createRace());
  const done = state.workers.every((worker) => worker.phase === "done");
  const step = (index: number) => setState((current) => stepRace(current, index));
  const interleave = () => setState((current) => [0, 1, 0, 1].reduce(stepRace, createRace(current.mode)));
  return (
    <figure className="race-workbench">
      <div className="practice-kicker">Interactive model · you choose the schedule</div>
      <h3>Two deposits. Where did the missing 100 cents go?</h3>
      <p>Each worker must read the balance, add 100, then write. Before clicking, predict what happens if both read before either writes.</p>
      <div className="practice-controls" role="group" aria-label="Synchronization mode">
        {["unsafe", "mutex"].map((mode) => <button type="button" key={mode} aria-pressed={state.mode === mode} onClick={() => setState(createRace(mode))}>{mode === "unsafe" ? "Without a mutex" : "With a mutex"}</button>)}
      </div>
      <div className="race-memory">
        {state.workers.map((worker, index) => (
          <div className={`race-worker ${worker.phase === "done" ? "is-done" : ""}`} key={index}>
            <strong>Worker {index === 0 ? "A" : "B"}</strong>
            <span>Own snapshot: <b>{worker.snapshot ?? "not read"}</b></span>
            <span className="race-transfer" key={worker.phase} aria-hidden="true">{worker.phase === "write" ? "snapshot + 100 → balance" : worker.phase === "done" ? "write complete" : "balance → snapshot"}</span>
            <button type="button" disabled={worker.phase === "done"} onClick={() => step(index)}>{worker.phase === "done" ? "Done" : worker.phase === "read" ? `Read as ${index === 0 ? "A" : "B"}` : `Write as ${index === 0 ? "A" : "B"}`}</button>
          </div>
        ))}
        <div className={`race-balance ${done && state.balance !== 1200 ? "is-lost" : ""}`}>
          <span>Shared balance · cents</span><strong key={state.balance}>{state.balance.toLocaleString()}</strong>
          <span>Expected after both: 1,200</span>
          <span>Mutex: {state.mode === "unsafe" ? "not used" : state.owner === null ? "free" : `held by ${state.owner === 0 ? "A" : "B"}`}</span>
        </div>
      </div>
      <p className="race-narration" aria-live="polite">{state.history.at(-1)}</p>
      {done && <p className="race-result">{state.balance === 1200 ? "Both deposits survived. Explain which ordering made that possible." : "Lost update: both workers added to the same old snapshot. One deposit overwrote the other."}</p>}
      <div className="practice-controls">
        <button type="button" onClick={interleave}>Try A read → B read → A write → B write</button>
        <button type="button" onClick={() => setState(createRace(state.mode))}>Reset schedule</button>
      </div>
      <details><summary>Inspect the schedule</summary><ol>{state.history.map((entry, i) => <li key={i}>{entry}</li>)}</ol></details>
      <figcaption>With the mutex, B&apos;s read must wait until A unlocks. Click B again after A finishes. This model illustrates a lost update; real data races violate Go&apos;s memory model and need the race detector.</figcaption>
    </figure>
  );
}
