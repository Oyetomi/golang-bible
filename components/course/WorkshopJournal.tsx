"use client";

import { useEffect, useState } from "react";

const EVIDENCE = ["My implementation passes the acceptance tests", "I added a test that catches another plausible mistake", "I can explain the invariant and the failure without reading the reference", "I rebuilt the core idea from memory on a later day"];

export function WorkshopJournal({ id, question }: { id: string; question: string }) {
  const [checks, setChecks] = useState<boolean[]>(EVIDENCE.map(() => false));
  const [note, setNote] = useState("");
  const [status, setStatus] = useState("");
  useEffect(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(`gb-workshop-${id}`) ?? "null");
      if (saved) {
        if (Array.isArray(saved.checks)) setChecks(EVIDENCE.map((_, i) => saved.checks[i] === true));
        if (typeof saved.note === "string") setNote(saved.note);
      }
    } catch { /* no saved journal */ }
  }, [id]);
  const save = () => {
    try {
      localStorage.setItem(`gb-workshop-${id}`, JSON.stringify({ checks, note }));
      setStatus("Saved in this browser.");
    } catch { setStatus("Browser storage is unavailable. Copy your explanation into a file of your own."); }
  };
  return (
    <div className="workshop-journal">
      <h4>After coding: save your notes</h4>
      <p>Tick each statement when it is true for you. Your ticks and your notes stay in this browser. They don&apos;t run or grade your code.</p>
      {EVIDENCE.map((label, i) => <label className="evidence-check" key={label}><input type="checkbox" checked={checks[i]} onChange={(e) => { setChecks(checks.map((v, j) => j === i ? e.target.checked : v)); setStatus(""); }} />{label}</label>)}
      <label className="debrief-label" htmlFor={`debrief-${id}`}>{question}</label>
      <textarea id={`debrief-${id}`} rows={4} value={note} placeholder="Explain it in your own words. Name the failure, why it happens, and the evidence for your fix." onChange={(e) => { setNote(e.target.value); setStatus(""); }} />
      <button type="button" onClick={save}>Save my notes</button>
      <span role="status">{status}</span>
    </div>
  );
}
