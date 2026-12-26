"use client";

import { useEffect } from "react";
import Link from "next/link";

export default function ErrorBoundary({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    console.error("The Go Bible Runtime Error:", error);
  }, [error]);

  return (
    <div className="message-page">
      <p className="message-code">panic: recovered</p>
      <h1>This page stopped working</h1>
      <p>Your progress is safe in this browser. Try the page again, or go back to the home page.</p>
      <div>
        <button type="button" className="btn btn-gold" onClick={() => reset()}>Try again</button>
        <Link className="btn btn-outline" href="/">Home</Link>
      </div>
    </div>
  );
}
