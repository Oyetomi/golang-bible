"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { formatGo } from "@/lib/gofmt";
import { Icon } from "@/components/ui/Icon";
import { ask, Changed, NoDojo, type DeskFile, type DeskPage, type DeskResult, type DeskTrack } from "./api";
import { Editor, type EditorHandle } from "./Editor";
import { recordExercise } from "@/lib/gamification";
import { closeDojo, dojoIsOff, loadList, report, useDojo, type Now } from "./store";

/* While a check runs, the last result stays in view. `first` is the check of code that nobody has touched yet. */
type Run = { kind: "idle" } | { kind: "running"; result?: DeskResult } | { kind: "done"; result: DeskResult; first?: boolean } | { kind: "error"; text: string };
const PAUSE = 700; // ms without typing before the checks run

/* The task or the lesson on the left, your code and the checks on the right.
   dojo runs the code on this computer; the files are the ones in your workspace,
   so you can go on in your own editor at any time. */
export function Workbench() {
  const [tracks, setTracks] = useState<DeskTrack[] | null>(null);
  const [page, setPage] = useState<DeskPage | null>(null);
  const [missing, setMissing] = useState(false);
  const [problem, setProblem] = useState("");

  const refresh = useCallback(async () => {
    const data = await loadList();
    setTracks(data.tracks);
    return data;
  }, []);

  const open = useCallback(async (id: string) => {
    try {
      setPage(await ask<DeskPage>("start", { id }));
      setProblem("");
      history.replaceState(history.state, "", `/dojo?x=${id}`);
    } catch (e) {
      if (e instanceof NoDojo) setMissing(true);
      else setProblem((e as Error).message);
    }
  }, []);

  const begin = useCallback(async () => {
    try {
      const data = await refresh();
      setMissing(false);
      const wanted = new URLSearchParams(location.search).get("x");
      const known = data.tracks.some((x) => x.exercises.some((e) => e.id === wanted));
      await open(known ? wanted! : data.open);
    } catch (e) {
      if (e instanceof NoDojo) setMissing(true);
      else setProblem((e as Error).message);
    }
  }, [open, refresh]);
  useEffect(() => { void begin(); }, [begin]);

  if (missing) return <Missing retry={begin} />;
  if (!page || !tracks) return <div className="wb-wait" role="status">{problem || "Opening your exercise…"}</div>;
  return <Desk key={page.id} page={page} tracks={tracks} open={open} refresh={refresh} gone={() => setMissing(true)} />;
}

/** One exercise in the panel beside a chapter. */
export function Beside({ id, note }: { id: string; note?: string }) {
  const [page, setPage] = useState<DeskPage | null>(null);
  const [missing, setMissing] = useState(false);
  const [problem, setProblem] = useState("");
  const tracks = useDojo().list?.tracks ?? [];
  const begin = useCallback(async () => {
    try {
      await loadList();
      setPage(await ask<DeskPage>("start", { id }));
      setMissing(false);
    } catch (e) {
      if (e instanceof NoDojo) setMissing(true);
      else setProblem((e as Error).message);
    }
  }, [id]);
  useEffect(() => { void begin(); }, [begin]);
  const close = <button type="button" className="btn btn-ghost btn-icon wb-close" data-dock-close onClick={closeDojo} aria-label="Close the exercise" title="Close (D)"><Icon name="close" /></button>;
  if (missing) return <>{close}<Missing retry={begin} /></>;
  if (!page) return <>{close}<div className="wb-wait" role="status">{problem || "Opening your exercise…"}</div></>;
  return <Desk page={page} tracks={tracks} note={note} beside={close} open={() => {}} refresh={loadList} gone={() => setMissing(true)} />;
}

function Missing({ retry }: { retry: () => void }) {
  return (
    <div className="wb-missing">
      <h1>Write Go next to the lesson</h1>
      <p>Your code runs on your own computer, and the part that runs it isn&apos;t on right now.</p>
      <ol>
        <li>Open <strong>The Go Bible</strong> from your Applications, or type <code>pnpm run dev</code> in the <code>golang-bible</code> folder.</li>
        <li>Your browser opens the book again, and everything here works.</li>
      </ol>
      <button type="button" className="btn btn-outline" onClick={retry}>Try again</button>
    </div>
  );
}

function Desk({ page, tracks, note, beside, open, refresh, gone }: {
  /** The close button of the panel. Without it, this is the page /dojo. */
  beside?: React.ReactNode;
  page: DeskPage; tracks: DeskTrack[]; note?: string; open: (id: string) => void; refresh: () => Promise<unknown>; gone: () => void;
}) {
  const track = tracks.find((t) => t.exercises.some((x) => x.id === page.id)) ?? tracks[0];
  const list = track?.exercises ?? [];
  const everything = tracks.flatMap((t) => t.exercises);
  const next = everything[everything.findIndex((x) => x.id === page.id) + 1];
  const [side, setSide] = useState<"task" | "lesson">("task");
  const [opened, setOpened] = useState(false);
  const readLesson = () => { setOpened(true); setSide("lesson"); };
  const [hints, setHints] = useState(page.hints);
  const fresh = useRef(""); // the hint you just asked for, so it scrolls into view
  const [run, setRun] = useState<Run>({ kind: "idle" });
  const again = useRef(false); // something changed while a check was running
  const typed = useRef<string | null>(null); // the last text, for when the page closes
  const [saved, setSaved] = useState(true);
  const [newer, setNewer] = useState<DeskFile | null>(null);
  const [asking, setAsking] = useState(false);
  // The parent makes new functions whenever it draws. Kept here, they don't start the checks again.
  const parent = useRef({ refresh, gone });
  useEffect(() => { parent.current = { refresh, gone }; });
  const editor = useRef<EditorHandle | null>(null);
  const file = useRef(page.files[0]); // the text that is on disk, as far as this page knows
  const busy = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const fail = useCallback((e: unknown) => {
    if (e instanceof NoDojo) { dojoIsOff(); parent.current.gone(); }
    else if (e instanceof Changed) setNewer(e.files.find((f) => f.name === file.current.name) ?? null);
    else setRun({ kind: "error", text: (e as Error).message });
    return false;
  }, []);

  const save = useCallback(async () => {
    clearTimeout(timer.current);
    const text = editor.current?.text();
    if (text === undefined || text === file.current.text) { setSaved(true); return true; }
    try {
      const { files } = await ask<{ files: DeskFile[] }>("save", { id: page.id, files: [{ ...file.current, text }] });
      file.current = files[0];
      setSaved(editor.current?.text() === text);
      return true;
    } catch (e) {
      return fail(e);
    }
  }, [fail, page.id]);

  /** Saves and runs the checks. `tidy` also formats, which could move the text under a cursor that is typing. */
  const check = useCallback(async (tidy: boolean, first = false) => {
    if (busy.current) { again.current = true; return; }
    busy.current = true;
    do {
      again.current = false;
      if (!editor.current) break;
      if (tidy) {
        const { formatted, changed: tidied } = await formatGo(editor.current.text());
        if (tidied) editor.current?.replace(formatted);
      }
      if (!(await save())) break;
      setRun((r) => ({ kind: "running", result: r.kind === "done" || r.kind === "running" ? r.result : undefined }));
      try {
        const result = await ask<DeskResult>("run", { id: page.id });
        if (again.current) continue; // the code has moved on, so this result is old
        setRun({ kind: "done", result, first });
        if (result.passed) { recordExercise(`dojo:${page.id}`); await parent.current.refresh(); }
      } catch (e) {
        fail(e);
      }
    } while (again.current);
    busy.current = false;
  }, [fail, page.id, save]);

  const changed = useCallback(() => {
    setSaved(false);
    typed.current = editor.current?.text() ?? null;
    if (busy.current) again.current = true;
    clearTimeout(timer.current);
    timer.current = setTimeout(() => void check(false), PAUSE);
  }, [check]);

  // Check at once, so you see what is asked before you write anything.
  useEffect(() => { void check(false, true); }, [check]);

  // Nothing you typed is lost when you close the exercise or the window.
  useEffect(() => {
    const keepIt = () => {
      if (typed.current === null || typed.current === file.current.text) return;
      const text = typed.current;
      typed.current = null;
      ask("save", { id: page.id, files: [{ ...file.current, text }] }, true).catch(() => {});
    };
    window.addEventListener("pagehide", keepIt);
    return () => { window.removeEventListener("pagehide", keepIt); keepIt(); };
  }, [page.id]);

  useEffect(() => {
    const result = run.kind === "done" || run.kind === "running" ? run.result : undefined;
    const phase: Now["phase"] = run.kind === "idle" ? "ready" : run.kind === "running" ? "checking" : run.kind === "error" ? "problem"
      : run.result.passed ? "passed" : run.result.stuck ? "stuck" : run.result.build?.length ? "build" : "failed";
    report({ title: page.title, file: page.files[0].name, saved, phase, held: result?.rules.filter((r) => r.ok).length ?? 0, total: result?.rules.length ?? 0 });
  }, [page, run, saved]);
  useEffect(() => () => report(null), []);

  // Take over what you save in another editor. Text that you typed here wins
  // until you choose.
  useEffect(() => {
    const look = setInterval(async () => {
      if (document.hidden || busy.current || editor.current?.text() !== file.current.text) return;
      try {
        const { files } = await ask<{ files: DeskFile[] }>(`files?id=${page.id}`);
        if (files[0].version !== file.current.version && editor.current?.text() === file.current.text) {
          file.current = files[0];
          editor.current.replace(files[0].text);
          void check(false);
        }
      } catch { /* the next click says it */ }
    }, 1000);
    return () => { clearInterval(look); clearTimeout(timer.current); };
  }, [check, page.id]);

  const keep = async (mine: boolean) => {
    if (!newer) return;
    file.current = newer;
    if (!mine) { editor.current?.replace(newer.text); setSaved(true); }
    setNewer(null);
    void check(false);
  };
  const reset = async () => {
    setAsking(false);
    try {
      const { files } = await ask<{ files: DeskFile[] }>("reset", { id: page.id });
      file.current = files[0];
      editor.current?.replace(files[0].text);
      setSaved(true);
      typed.current = null;
      void check(false, true);
    } catch (e) { fail(e); }
  };
  const hint = async () => {
    try {
      const { hints: all } = await ask<{ hints: string[] }>("hint", { id: page.id });
      fresh.current = all[all.length - 1];
      setHints(all);
    } catch (e) { fail(e); }
  };
  const go = async (id: string) => { if (await save()) open(id); };
  const passed = run.kind === "done" && run.result.passed;
  const hintButton = hints.length < page.hintCount && (
    <button type="button" className="btn btn-outline" onClick={hint}>Show hint {hints.length + 1} of {page.hintCount}</button>
  );
  const task = (
    <div className="wb-task">
      <h1>{page.title}</h1>
      <p>{page.task}</p>
      {note && <p className="wb-new">{note}</p>}
      {page.example && <div className="wb-example"><span>Example</span><p>{page.example}</p></div>}
      {!beside && <h2>Stuck?</h2>}
      {hints.length > 0 && <ol className="wb-hints">{hints.map((h) => <li key={h} ref={beside && h === fresh.current ? (el) => el?.scrollIntoView({ block: "nearest" }) : undefined}>{h}</li>)}</ol>}
      {!beside && (
        <div className="wb-help">
          {hintButton}
          <button type="button" className="btn btn-ghost" onClick={readLesson}>Read the lesson</button>
        </div>
      )}
    </div>
  );

  return (
    <div className={beside ? "wb wb-beside" : "wb"}>
      {beside ? (
        <section className="wb-side" aria-label="Task">
          <div className="wb-bar"><span className="wb-where">{track?.title}, {list.filter((x) => x.done).length} of {list.length} solved</span>{hintButton}{beside}</div>
          {task}
        </section>
      ) : (
      <section className="wb-side" aria-label="Task and lesson">
        <div className="wb-bar">
          <div className="segmented" role="tablist" aria-label="What to read">
            <button type="button" role="tab" aria-selected={side === "task"} onClick={() => setSide("task")}>Task</button>
            <button type="button" role="tab" aria-selected={side === "lesson"} onClick={readLesson}>Lesson</button>
          </div>
          <select className="wb-track" aria-label="Choose a group of exercises" value={track?.title}
            onChange={(e) => { const t = tracks.find((x) => x.title === e.target.value)!; void go((t.exercises.find((x) => !x.done) ?? t.exercises[0]).id); }}>
            {tracks.map((t) => <option key={t.title} value={t.title}>{t.title}, {t.exercises.filter((x) => x.done).length} of {t.exercises.length} solved</option>)}
          </select>
        </div>
        <div className="wb-read">
          {/* It stays once it is open, so you come back to the line you were reading. */}
          {opened && <iframe className="wb-lesson" data-away={side !== "lesson" || undefined} src={page.lesson} title={`Lesson for ${page.title}`} />}
          {side === "task" && task}
        </div>
        <nav className="wb-steps" aria-label={`Exercises in ${track?.title}`}>
          {list.map((x, i) => (
            <button key={x.id} type="button" className={x.done ? "is-done" : ""} aria-current={x.id === page.id ? "step" : undefined}
              title={x.title} aria-label={`${i + 1}: ${x.title}${x.done ? ", done" : ""}`} onClick={() => go(x.id)}>
              {x.done ? <Icon name="check" size={13} /> : i + 1}
            </button>
          ))}
        </nav>
      </section>
      )}

      <section className="wb-work" aria-label="Your code and the checks">
        <div className="wb-bar">
          <span className="wb-file"><Icon name="code" size={14} />{file.current.name}</span>
          <span className="wb-saved">{saved ? "Saved" : "Saving…"}</span>
          <div className="wb-actions">
            {asking ? (
              <>
                <span className="wb-ask">Start again? dojo keeps a copy of your code.</span>
                <button type="button" className="btn btn-outline" onClick={reset}>Start again</button>
                <button type="button" className="btn btn-ghost" onClick={() => setAsking(false)}>Cancel</button>
              </>
            ) : (
              <>
                <button type="button" className="btn btn-ghost" onClick={() => setAsking(true)}>Start again</button>
                {page.editor && <button type="button" className="btn btn-outline" onClick={async () => { if (await save()) ask("editor", { id: page.id }).catch(fail); }}>Open in {page.editor}</button>}
                {passed && beside && <button type="button" className="btn btn-gold" data-dock-close onClick={closeDojo}>Keep reading</button>}
                {passed && !beside && next
                  ? <button type="button" className="btn btn-gold" onClick={() => go(next.id)}>Next exercise</button>
                  : !passed && <button type="button" className="btn btn-outline" onClick={() => check(true)} title="The checks also run by themselves when you stop typing">Check now <kbd className="wb-kbd">⌘S</kbd></button>}
              </>
            )}
          </div>
        </div>
        {newer && (
          <div className="wb-newer" role="alert">
            <span>You changed this file in another editor, too.</span>
            <button type="button" className="btn btn-outline" onClick={() => keep(false)}>Use the other version</button>
            <button type="button" className="btn btn-outline" onClick={() => keep(true)}>Keep this one</button>
          </div>
        )}
        <Editor name={page.files[0].name} start={page.files[0].text} handle={editor} onChange={changed} onRun={() => check(true)} />
        <Results run={run} explain={page.explain} last={!beside && !next} done={page.done} goTo={(l, c) => editor.current?.goTo(l, c)} />
      </section>
    </div>
  );
}

function Results({ run, explain, last, done, goTo }: {
  run: Run; explain: string; last: boolean; done: boolean; goTo: (line: number, column: number) => void;
}) {
  const box = useRef<HTMLDivElement | null>(null);
  useEffect(() => { if (run.kind === "done") box.current?.scrollTo(0, 0); }, [run]);
  const result = run.kind === "done" || run.kind === "running" ? run.result : undefined;
  const build = result?.build ?? [];
  let head = "Checking your code…", tone = "";
  if (run.kind === "error") { head = run.text; tone = "bad"; }
  if (run.kind === "done") {
    const held = run.result.rules.filter((r) => r.ok).length, total = run.result.rules.length;
    if (run.result.passed) { head = done && run.first ? "You solved this one before. Change it as you like." : `Solved. All ${total} checks pass.`; tone = "good"; }
    else if (run.result.stuck) { head = "Your program didn't stop, so dojo ended it after 5 seconds. Does every loop reach its end?"; tone = "bad"; }
    else if (build.length > 0) head = "Go can't build this yet";
    else if (run.first) head = `${total - held} of ${total} checks left. This is what your code has to do:`;
    else { head = `${held} of ${total} checks pass`; tone = "bad"; }
  }
  return (
    <div className="wb-results" ref={box}>
      <p className={`wb-verdict ${tone}`} role="status">
        {run.kind === "running" && <i className="wb-pulse" aria-hidden="true" />}{head}
      </p>
      {build.length > 0 && (
        <ul className="wb-build">
          {build.map((line, i) => {
            const m = line.match(/^(?:vet: )?(?:\S*\/)?[\w-]+\.go:(\d+):(?:(\d+):)?\s*(.*)$/);
            return (
              <li key={i}>
                {m ? <button type="button" onClick={() => goTo(Number(m[1]), Number(m[2] ?? 1))}><span>Line {m[1]}</span>{m[3]}</button> : <code>{line}</code>}
              </li>
            );
          })}
        </ul>
      )}
      {build.length === 0 && result && !result.stuck && (
        <ul className="wb-rules">
          {[...result.rules].sort((a, b) => Number(a.ok) - Number(b.ok)).map((r) => (
            <li key={r.name} className={r.ok ? "good" : "bad"}>
              <Icon name={r.ok ? "check" : "close"} size={14} />
              <div>
                <span>{r.name}</span>
                {(r.details ?? []).map((d, i) => <code key={i}>{d}</code>)}
                {r.more > 0 && <small>and {r.more} more like this</small>}
              </div>
            </li>
          ))}
        </ul>
      )}
      {result?.panicked && !result.stuck && <p className="wb-note">Your program stopped with a panic, so later checks couldn&apos;t run.</p>}
      {(result?.stuck ? [] : result?.log ?? []).slice(0, 6).map((line, i) => <code className="wb-log" key={i}>{line}</code>)}
      {result?.passed && explain && <div className="wb-explain"><strong>Before you move on, answer in your own words:</strong><p>{explain}</p></div>}
      {result?.passed && last && <p className="wb-note">That was the last exercise here. Go on in your terminal with <code>dojo auto</code>.</p>}
    </div>
  );
}
