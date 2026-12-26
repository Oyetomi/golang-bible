"use client";

import { useEffect, useState } from "react";
import { Gopher, type GopherRole } from "@/components/course/Gopher";
import { recordQuickCheck } from "@/lib/gamification";
import { playBuzzer, playClick, playSuccess } from "@/lib/sound";
import { triggerConfetti } from "@/lib/confetti";
import { highlightGo } from "@/lib/highlight";
import { useTaskKey, useChapterProgress, usePlayerProfile } from "./Progress";
import { taskSolved } from "@/lib/progress-keys.mjs";

type PredictLabProps = {
  prompt?: string;
  code: string;
  options: string[];
  answer: number;
  output: string;
  explain: string;
  role?: GopherRole;
};

type Phase = "predict" | "revealed";

export function PredictLab({
  prompt = "What does this print?",
  code,
  options,
  answer,
  output,
  explain,
  role = "scientist",
}: PredictLabProps) {
  const taskKey = useTaskKey("check", prompt, code);
  const [picked, setPicked] = useState<number | null>(null);
  const [phase, setPhase] = useState<Phase>("predict");
  const profile = usePlayerProfile();
  const task = useChapterProgress().tasks.find((item) => item.id === taskKey);
  useEffect(() => {
    if (task && taskSolved(task, profile)) { setPicked(answer); setPhase("revealed"); }
  }, [task, profile, answer]);

  const pick = (i: number) => {
    if (phase !== "predict") return;
    setPicked(i);
    setPhase("revealed");
    if (i === answer) {
      recordQuickCheck(taskKey);
      playSuccess();
      triggerConfetti();
    } else {
      playBuzzer();
    }
  };

  const handleRetry = () => {
    setPicked(null);
    setPhase("predict");
    playClick();
  };

  const correct = picked === answer;

  return (
    <div className="pl">
      <div className="pl-head">
        <span className="pl-tag">Predict &amp; explain</span>
        <span className="pl-q">{prompt}</span>
      </div>

      <pre className="pl-code">
        <code dangerouslySetInnerHTML={{ __html: highlightGo(code) }} />
      </pre>

      <div className="pl-opts">
        {options.map((o, i) => {
          const state =
            phase !== "revealed"
              ? ""
              : i === answer
                ? "ok"
                : i === picked
                  ? "no"
                  : "dim";
          return (
            <button
              key={i}
              className={`pl-opt ${state} ${picked === i && phase !== "revealed" ? "picked" : ""}`}
              disabled={phase !== "predict"}
              onClick={() => pick(i)}
              type="button"
            >
              <span className="pl-mark">
                {phase === "revealed" && i === answer
                  ? "✓"
                  : phase === "revealed" && i === picked
                    ? "✗"
                    : String.fromCharCode(65 + i)}
              </span>
              {o}
            </button>
          );
        })}
      </div>

      {phase === "revealed" && (
        <div className="pl-reveal">
          <div className="pl-term" aria-label="Expected program output">
            <div className="pl-term-bar">
              <span className="pl-dot pl-dot-r" />
              <span className="pl-dot pl-dot-y" />
              <span className="pl-dot pl-dot-g" />
              <span className="pl-term-title">expected output · authored example</span>
            </div>
            <pre className="pl-term-body">{output}</pre>
          </div>
          <div className={`pl-fb ${correct ? "pl-ok" : "pl-no"}`}>
            <span className="pl-fb-gopher" aria-hidden>
              <Gopher
                pose={correct ? "happy" : "blocked"}
                state={correct ? "ok" : "warn"}
                size={40}
                role={role}
                title={correct ? "called it" : "not quite"}
              />
            </span>
            <div className="pl-fb-body">
              <span className="pl-fb-text">
                <strong>{correct ? "You called it." : "Not quite."}</strong> {explain}
              </span>
              {!correct && (
                <button className="pl-retry-btn" onClick={handleRetry} type="button">
                  Try again
                </button>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
