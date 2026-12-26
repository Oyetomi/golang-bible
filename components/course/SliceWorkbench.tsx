"use client";

import { useState } from "react";
import { createSlice, appendSlice, mutateSlice } from "@/lib/slice-model.mjs";

export function SliceWorkbench() {
  const [state, setState] = useState(() => createSlice());
  const alias = state.detached ?? state.original;
  return (
    <figure className="slice-workbench">
      <div className="practice-kicker">Interactive memory model</div>
      <h3>A copied slice header can still share the same elements</h3>
      <p>Predict first: after appending to <code>alias</code>, will changing <code>alias[0]</code> also change <code>base[0]</code>? Compare a full array with one that has spare room.</p>
      <div className="practice-controls" role="group" aria-label="Starting capacity">
        {[4, 2].map((capacity) => <button type="button" key={capacity} aria-pressed={state.capacity === capacity} onClick={() => setState(createSlice(capacity))}>Start with capacity {capacity}{capacity === 4 ? " · spare room" : " · full"}</button>)}
      </div>
      <pre className="model-code" data-language="go"><code>{[`base := make([]int, 2, ${state.capacity})`, "base[0], base[1] = 10, 20", "alias := base", ...state.operations].join("\n")}</code></pre>
      <div className="slice-headers">
        <div><strong>base</strong><span>pointer → A · len 2 · cap {state.capacity}</span><code>[{state.original.slice(0, 2).join(" ")}]</code></div>
        <div className={state.detached ? "is-detached" : ""}><strong>alias</strong><span>pointer → {state.detached ? "B" : "A"} · len {state.appended ? 3 : 2} · {state.detached ? "new capacity ≥ 3" : `cap ${state.capacity}`}</span><code>[{alias.slice(0, state.appended ? 3 : 2).join(" ")}]</code></div>
      </div>
      <div className="slice-array"><strong>Array A</strong>{state.original.map((value, index) => <div className="slice-cell" key={index}><small>[{index}]</small><b key={value}>{value ?? "unused"}</b></div>)}</div>
      {state.detached && <div className="slice-array is-detached"><strong>Array B</strong>{state.detached.map((value, index) => <div className="slice-cell" key={index}><small>[{index}]</small><b key={value}>{value}</b></div>)}</div>}
      <p className="race-narration" aria-live="polite">{state.action}</p>
      <div className="practice-controls">
        <button type="button" disabled={state.appended} onClick={() => setState(appendSlice)}>alias = append(alias, 99)</button>
        <button type="button" disabled={alias[0] === 77} onClick={() => setState(mutateSlice)}>alias[0] = 77</button>
        <button type="button" onClick={() => setState(createSlice(state.capacity))}>Reset memory</button>
      </div>
      <figcaption>Unused array slots contain zero values. Length controls what a slice can index. Go chooses the new array&apos;s capacity when it grows; this diagram leaves the exact growth size unspecified.</figcaption>
    </figure>
  );
}
