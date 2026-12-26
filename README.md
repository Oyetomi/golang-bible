<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/go-bible-icon-dark.svg">
    <img src=".github/assets/go-bible-icon.svg" width="128" height="128" alt="The Go Bible">
  </picture>
</p>

<h1 align="center">The Go Bible</h1>

<p align="center">
  <b>A visual, verified course for learning Go properly: from your first <code>package main</code> to distributed systems and fintech.</b><br>
  Explore Go mechanisms through animation, compile-checked examples and hands-on workshops targeting Go 1.27.
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="Next.js" src="https://img.shields.io/badge/Next.js-15-000000?logo=nextdotjs&logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-19-149ECA?logo=react&logoColor=white">
  <img alt="MDX" src="https://img.shields.io/badge/MDX-content-FCB32C?logo=mdx&logoColor=black">
  <img alt="Chapters" src="https://img.shields.io/badge/chapters-167-0b83a8">
</p>

<p align="center">
  <img src=".github/assets/screenshot-chapter.png" width="880" alt="A chapter in the dark theme: a goroutine animation between the text and runnable code, with the chapter's contents on the right">
</p>

---

## What this is

**The Go Bible** is an interactive Go course built with Next.js, React and MDX. It is written to be read slowly:

- **A route map for every chapter.** Each chapter opens with its stops, says *Stop N of M* at every section, and breaks each mechanism into numbered steps: one idea per step, the picture before the code.
- **Animations of the real domain.** Scheduling happens in a bank hall, seat booking in a cinema auditorium, background jobs in a post room, and goroutines are gophers you can step through frame by frame.
- **Real programs, real output.** Examples are complete programs against real dependencies (Postgres, Redis Cluster, etcd, Pebble, Asynq, River and so on) and the output shown is the output they produced. No `foo`/`bar`, no `...` elisions, no mocked results.
- **Verified on Go 1.27.** The snippet runner compiles standalone Go programs. Badges show how many standard-library programs compiled, when they were checked, and only appear while the chapter matches its recorded source hash. Compilation does not verify runtime behavior or displayed output.
- **Practice with explicit evidence.** Browser self-check labs unlock a flag when a clean run prints the expected sentinel. The lab audit checks that shipped starters do not already pass; it does not verify their reference fixes. The practice exercises run on the reader's own computer; CI runs the same acceptance tests against every broken starter and every reference, including the race detector and a single CPU.
- **Teaching review.** Shared progress tracking and animation controls support the full course. Early chapters now include explorable slice/race models and local workshops. The structural review in `audit/teaching/inventory.md` covers all chapters; it is not a claim that every explanation has been rewritten or fact-checked.
- **Measured, not guessed.** Charts compare results from real runs, and a chart can't be built without saying how its numbers were measured.
- **Runnable in the browser.** Code blocks run in a Go sandbox via [Codapi](https://codapi.org/); GoLens explains a line's syntax when you hover it.

## The tracks (167 chapters)

| Track | What you build and learn | Chapters |
| :--- | :--- | :---: |
| **Part 1: The Language** | Syntax and types, value semantics, interfaces and errors, goroutines and channels, generics, context, testing and TDD, HTTP clients and servers, SQL, auth, caching, microservices, Docker, static binaries, deployment | **28** |
| **Part 2: Production Engineering** | The runtime scheduler, correctness under concurrency, a multi-replica cinema booking service, debugging, performance, observability, reliability with injected faults, background jobs, config, architecture, gRPC, MCP, replication, sharding on Redis Cluster, storage engines (Pebble, bbolt, Parquet), partial failures and clocks, consensus on a real etcd cluster | **24** |
| **Part 3: Fintech** | Exact money, double-entry ledgers, transactions and consistency, idempotency, messaging and event buses, Kafka, Watermill, external payment systems, auditability, batch processing, security, resilience under load, a capstone | **15** |
| **Part 4: Infrastructure** | Containers, Linux, networking, IaC, Kubernetes, SRE, canaries, supply chains and AWS | **11** |
| **Build Your Own Redis** | A store, tests, expiry, RESP, concurrency, shutdown, pub/sub and crash recovery | **15** |
| **Domain-Driven and Event-Driven Go** | One card-disputes service, grown step by step: API contract, typed SQL, event storming, aggregates, bounded contexts, message handlers, outbox, event sourcing. 12 chapters are complete, 7 still get a second half, and 6 more are planned | **19** |
| **Specialist tracks** | DS&A and interview prep, common Go mistakes, web security, eBPF, fencing locks, zero-allocation systems, Wasm/WASI, Kubernetes operators, ReBAC/OpenFGA, ent, SSH servers, geospatial dispatch, AI agents, MCP platforms, vector databases, Temporal, NATS JetStream, OpenTelemetry processors, LLM features in production | **55** |

## Engineering practice

`exercises/` holds small Go programs that don't work yet, grouped into tracks. A runner in `tools/bible` copies each one to `my-work/`, runs its acceptance tests and shows them as plain rules. Everything happens on your computer.

- **47 short exercises** on the basics, types, collections, functions, and putting them together
- **Two small projects** in five steps each: a disk-usage command and a café shift-board API
- **The card-disputes service** in 75 steps, which goes with the Domain-Driven and Event-Driven Go chapters and needs a local Postgres from chapter 3 on
- **Three workshops**

```bash
go run -C tools/bible . start   # from this repository; then `run`, `hint`, `next`
```

Readers without the repository get the runner and the exercises as one archive from `/practice`, which `pnpm dev` and `pnpm build` create. That page also explains the first five minutes, lists every track, and keeps a notebook for the three workshops in the browser. To add an exercise, read [`exercises/README.md`](exercises/README.md).

```bash
pnpm verify:workshops  # every starter fails readably; every reference passes -race, on one CPU too
pnpm test              # formatter, model, identity and verification regressions
pnpm audit:teaching    # regenerate the structural teaching review
```

## Reading experience

<p align="center">
  <img src=".github/assets/screenshot-home.png" width="440" alt="The home page in the light theme: what to read next, progress by part, and the course as a table">
  <img src=".github/assets/screenshot-stickers.png" width="400" alt="The sticker book with die-cut stickers and a Go-release timeline">
</p>

- **Dark by default, light one click away.** The home page shows what to read next, your progress in every part, and the whole course as a table. The choice of theme is remembered and applied before the first paint.
- **Levels named after Go's history.** Your level climbs through Go releases, from the Go 1 compatibility promise (2012) through the self-hosted compiler, modules, generics and iterators to Go 1.27. Each era says what that release changed.
- **A sticker book.** Twenty die-cut stickers for running code, answering quick checks, capturing lab flags, keeping a streak and finishing chapters. Rarer stickers are scalloped or starburst-cut with a holographic foil, and each collected sticker carries a piece of Go history.
- **Reader tools.** Search (⌘K), a contents list that follows you down the chapter, a glossary of about 860 terms with links to the chapters that define them, a bookmark that returns you to the exact spot, focus mode, adjustable text size and a scratchpad for Go. Press `?` for every keyboard shortcut.

## Getting started

Requires Node.js 20+ and pnpm.

```bash
git clone https://github.com/Oyetomi/golang-bible.git
cd golang-bible
pnpm install
pnpm dev          # http://localhost:3000
```

### Reading vs. editing

`pnpm dev` is for editing. It compiles a chapter on its first visit and remembers
it until its text changes, so it is slower than the built site. For reading, run
the production build:

```bash
pnpm build && pnpm start   # fast, pre-rendered chapters
```

A `next start` server keeps the build it booted with. If you run `pnpm build`
again while it is running, stop the server and start it again — otherwise it
serves stale chunks and chapter navigation becomes slow or broken.

### Checks

```bash
pnpm typecheck        # TypeScript
pnpm validate         # manifest and chapter structure
pnpm lint-mdx         # compile-check every MDX chapter
pnpm verify:snippets  # build and run the Go code in the chapters
pnpm verify:labs      # negative starter checks; does not test reference fixes
pnpm verify           # typecheck + learning-tool tests + validate + lint-mdx + snippets
pnpm build            # search index + static site
```

## Repository layout

```
golang-bible/
├── content/                  # the book
│   ├── part-1/ … part-4/     # chapters as MDX
│   ├── track-redis/          # project track after Part 1
│   ├── track-disputes/       # project track after Part 3
│   ├── appendix/
│   ├── _manifest.json        # routes, order and prerequisites
│   ├── _REBUILD_STANDARD.md  # how a chapter is written and verified
│   └── _verified.json        # per-chapter build results and toolchain
├── exercises/                # practice exercises: starters, acceptance tests, references
├── tools/bible/              # the runner that guides readers through them
├── modules/                  # the larger Go programs behind the chapters, with their saved output
├── range/                    # practice targets for the security chapters
├── audit/                    # fact checks with sources, and reviews of the chapters
├── app/                      # Next.js App Router: layout, pages, icon, theme
├── components/
│   ├── course/               # animations (CinemaAnim, BankAnim, PostRoomAnim, RuntimeStage…), playgrounds, labs, quizzes, the gopher
│   ├── gamification/         # sticker book, stickers, companion
│   └── nav/                  # sidebar, bookmarks, reading progress
├── lib/                      # content loading, glossary, Go eras and stickers, sound, search
├── public/                   # logo, icons and the search index
├── scripts/                  # snippet runner, lab verifier, validators, search index, icons
└── tests/                    # tests for the site and its tools
```

To add or change a chapter, read [`CONTRIBUTING.md`](CONTRIBUTING.md).

## Credits

The gopher mascot is inspired by the Go gopher, designed by [Renée French](https://reneefrench.blogspot.com/) and licensed under CC BY 4.0.

<p align="center">
  <sub>For engineers who want to understand what their Go is actually doing.</sub>
</p>
