"use client";

import { CodeEnhancer } from "@/components/CodeEnhancer";
import { CodeFold } from "@/components/CodeFold";
import { GoLens } from "@/components/GoLens";

/* The helpers that edit code blocks in the page. Render this inside the page,
   after its text, and never in the app shell. React can hydrate a page after
   the shell, and an effect in the shell would then edit the text first. React
   finds HTML that it doesn't expect (error 418) and draws the page again.

   For the same reason chapters have no loading.tsx. It sent every chapter as a
   grey skeleton with the real text in a hidden block behind it. */
export function ProseEnhancers() {
  return (
    <>
      <CodeEnhancer />
      <CodeFold />
      <GoLens />
    </>
  );
}
