"use client";

import { useEffect, useRef } from "react";
import { closeBrackets, closeBracketsKeymap } from "@codemirror/autocomplete";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { go } from "@codemirror/lang-go";
import { bracketMatching, HighlightStyle, indentOnInput, indentUnit, syntaxHighlighting } from "@codemirror/language";
import { EditorState } from "@codemirror/state";
import { drawSelection, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers } from "@codemirror/view";
import { tags as t } from "@lezer/highlight";

/* The same colours as the code in the chapters (app/globals.css). */
const colours = HighlightStyle.define([
  { tag: [t.keyword, t.modifier, t.controlKeyword, t.definitionKeyword, t.moduleKeyword], color: "var(--tok-kw)" },
  { tag: [t.typeName, t.standard(t.typeName), t.namespace], color: "var(--tok-type)" },
  { tag: [t.string, t.special(t.string), t.character], color: "var(--tok-str)" },
  { tag: [t.comment, t.lineComment, t.blockComment], color: "var(--tok-com)", fontStyle: "italic" },
  { tag: [t.function(t.variableName), t.function(t.definition(t.variableName)), t.function(t.propertyName)], color: "var(--tok-fn)" },
  { tag: [t.number, t.bool, t.null], color: "var(--tok-num)" },
  { tag: [t.operator, t.logicOperator, t.arithmeticOperator, t.compareOperator], color: "var(--tok-op)" },
]);

export interface EditorHandle {
  text(): string;
  /** Changes only the part that differs, so the cursor stays where it was. */
  replace(text: string): void;
  goTo(line: number, column: number): void;
  focus(): void;
}

export function Editor({ name, start, onChange, onRun, handle }: {
  name: string; start: string; onChange: () => void; onRun: () => void; handle: { current: EditorHandle | null };
}) {
  const box = useRef<HTMLDivElement | null>(null);
  const calls = useRef({ onChange, onRun });
  useEffect(() => { calls.current = { onChange, onRun }; });

  useEffect(() => {
    if (!box.current) return;
    const run = () => { calls.current.onRun(); return true; };
    let quiet = false; // a change that came from outside isn't the reader's
    const view = new EditorView({
      parent: box.current,
      state: EditorState.create({
        doc: start,
        extensions: [
          lineNumbers(), highlightActiveLine(), highlightActiveLineGutter(), drawSelection(), history(),
          indentUnit.of("\t"), EditorState.tabSize.of(4), indentOnInput(), bracketMatching(), closeBrackets(),
          go(), syntaxHighlighting(colours), EditorView.lineWrapping,
          keymap.of([
            { key: "Mod-Enter", run }, { key: "Mod-s", run, preventDefault: true },
            ...closeBracketsKeymap, ...defaultKeymap, ...historyKeymap, indentWithTab,
          ]),
          EditorView.contentAttributes.of({ "aria-label": `Code in ${name}`, spellcheck: "false" }),
          EditorView.updateListener.of((u) => { if (u.docChanged && !quiet) calls.current.onChange(); }),
        ],
      }),
    });
    handle.current = {
      text: () => view.state.doc.toString(),
      replace(text) {
        const old = view.state.doc.toString();
        if (old === text) return;
        let from = 0;
        while (from < old.length && from < text.length && old[from] === text[from]) from++;
        let end = 0;
        while (end < old.length - from && end < text.length - from && old[old.length - 1 - end] === text[text.length - 1 - end]) end++;
        quiet = true;
        view.dispatch({ changes: { from, to: old.length - end, insert: text.slice(from, text.length - end) } });
        quiet = false;
      },
      goTo(line, column) {
        const at = view.state.doc.line(Math.min(Math.max(line, 1), view.state.doc.lines));
        view.dispatch({ selection: { anchor: Math.min(at.from + Math.max(column - 1, 0), at.to) }, scrollIntoView: true });
        view.focus();
      },
      focus: () => view.focus(),
    };
    return () => { handle.current = null; view.destroy(); };
    // The parent gives each exercise its own key, so `start` never changes in here.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return <div className="wb-editor" ref={box} />;
}
