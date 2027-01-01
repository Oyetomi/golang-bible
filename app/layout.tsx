import type { Metadata, Viewport } from "next";
import Script from "next/script";
import { IBM_Plex_Mono, IBM_Plex_Sans } from "next/font/google";
import "./globals.css";
import "../components/course/course.css";
import "../components/course/practice.css";
import "../components/course/fundamentals.css";
import "../components/gamification/gamification.css";
import "./workspace.css";
import "../components/dojo/dojo.css";
import { AppShell } from "@/components/AppShell";

/* One family for the whole book: Plex Sans for words, Plex Mono for code,
   keys and numbers. */
const body = IBM_Plex_Sans({
  subsets: ["latin", "latin-ext"],
  weight: ["400", "500", "600", "700"],
  style: ["normal", "italic"],
  variable: "--font-body",
  display: "swap",
  fallback: ["ui-sans-serif", "system-ui", "sans-serif"],
});
const mono = IBM_Plex_Mono({
  subsets: ["latin", "latin-ext"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-mono",
  display: "swap",
  fallback: ["ui-monospace", "SFMono-Regular", "Menlo", "monospace"],
});

export const metadata: Metadata = {
  metadataBase: new URL("https://golangbible.dev"),
  title: {
    default: "The Go Bible — forged by the greatest Go engineer alive",
    template: "%s — The Go Bible",
  },
  description:
    "A visualization-heavy, Boot.dev-style Go course: from syntax to senior production engineer to fintech specialist.",
  openGraph: {
    title: "The Go Bible",
    description:
      "A visualization-heavy, Boot.dev-style Go course: from syntax to senior production engineer to fintech specialist.",
    url: "https://golangbible.dev",
    siteName: "The Go Bible",
    locale: "en_US",
    type: "website",
    images: [
      {
        url: "/icon-512.png",
        width: 512,
        height: 512,
        alt: "The Go Bible: a gopher reading an open book",
      },
    ],
  },
  twitter: {
    card: "summary",
    title: "The Go Bible",
    description:
      "A visualization-heavy, Boot.dev-style Go course: from syntax to senior production engineer to fintech specialist.",
  },
};

export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#ffffff" },
    { media: "(prefers-color-scheme: dark)", color: "#0a0a0b" },
  ],
};

/* Runs before first paint, so a reader who chose light never sees a dark
   flash. Dark is the default; the choice lives in localStorage "gb-theme".
   It also marks a chapter that is shown inside the dojo page. */
const themeScript = `try{if(localStorage.getItem("gb-theme")==="light")document.documentElement.dataset.theme="light"}catch(e){}if(self!==top)document.documentElement.dataset.inside=""`;

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html
      lang="en"
      data-theme="dark"
      data-scroll-behavior="smooth"
      className={`${body.variable} ${mono.variable}`}
      suppressHydrationWarning
    >
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body>
        <AppShell>{children}</AppShell>
        {/* Codapi powers the runnable <GoPlayground> blocks (Go sandbox). */}
        <Script
          src="https://unpkg.com/@antonz/codapi@0.19.10/dist/snippet.js"
          strategy="afterInteractive"
        />
      </body>
    </html>
  );
}
