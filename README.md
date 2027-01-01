<p align="center">
  <img src=".github/assets/go-bible-icon-dark.svg" width="128" height="128" alt="The Go Bible">
</p>

<h1 align="center">The Go Bible</h1>

<p align="center">
  <b>A visual, verified course for learning Go properly: from your first <code>package main</code> to distributed systems and fintech.</b><br>
  Explore Go mechanisms through animation, compile-checked examples and hands-on exercises for Go 1.27.
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="Next.js" src="https://img.shields.io/badge/Next.js-15-000000?logo=nextdotjs&logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-19-149ECA?logo=react&logoColor=white">
  <img alt="MDX" src="https://img.shields.io/badge/MDX-content-FCB32C?logo=mdx&logoColor=black">
  <img alt="Chapters" src="https://img.shields.io/badge/chapters-176-0b83a8">
</p>

<p align="center">
  <img src=".github/assets/reader-chapter-dark.png" width="880" alt="A chapter: a goroutine animation between the text and the code, with the course on the left and the chapter's contents on the right">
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

## The tracks (176 chapters)

| Track | What you build and learn | Chapters |
| :--- | :--- | :---: |
| **Part 1: The Language** | Syntax and types, value semantics, interfaces and errors, goroutines and channels, generics, context, testing and TDD, HTTP clients and servers, SQL, auth, caching, microservices, Docker, static binaries, deployment | **28** |
| **Part 2: Production Engineering** | The runtime scheduler, correctness under concurrency, a multi-replica cinema booking service, debugging, performance, observability, reliability with injected faults, background jobs, config, architecture, gRPC, MCP, replication, sharding on Redis Cluster, storage engines (Pebble, bbolt, Parquet), partial failures and clocks, consensus on a real etcd cluster | **24** |
| **Part 3: Fintech** | Exact money, double-entry ledgers, transactions and consistency, idempotency, messaging and event buses, Kafka, Watermill, external payment systems, auditability, batch processing, security, resilience under load, a capstone | **15** |
| **Part 4: Infrastructure** | Containers, Linux, networking, IaC, Kubernetes, SRE, canaries, supply chains and AWS | **11** |
| **Build Your Own Redis** | A store, tests, expiry, RESP, concurrency, shutdown, pub/sub and crash recovery | **15** |
| **Domain-Driven and Event-Driven Go** | One card-disputes service, grown step by step: API contract, typed SQL, event storming, aggregates, bounded contexts, message handlers, outbox, event sourcing, search. All 28 chapters are complete, up to a final project that kills its own database and proves that nothing was lost | **28** |
| **Specialist tracks** | DS&A and interview prep, common Go mistakes, web security, eBPF, fencing locks, zero-allocation systems, Wasm/WASI, Kubernetes operators, ReBAC/OpenFGA, ent, SSH servers, geospatial dispatch, AI agents, MCP platforms, vector databases, Temporal, NATS JetStream, OpenTelemetry processors, LLM features in production | **55** |

## Practise with dojo

The book explains, and **dojo** lets you try it. It runs in your terminal, gives you a small Go program with a gap or a mistake in it, and checks your fix. You write the code in your own editor, and nothing leaves your computer unless you ask an AI assistant to join you.

<p align="center">
  <img src=".github/assets/dojo-session.png" width="760" alt="A dojo session: the task, the file to edit, and two failed checks that show what the function returned and what was expected">
</p>

### Start

You need [Go 1.27](https://go.dev/dl/) or newer and this repository:

```bash
git clone https://github.com/Oyetomi/golang-bible.git
cd golang-bible
go run -C tools/dojo . auto     # begins with the easiest exercise and leads you on from there
```

To type just `dojo`, from any folder, install it once:

```bash
go install -C tools/dojo .      # goes to $(go env GOPATH)/bin, which must be on your PATH
dojo auto
```

`dojo doctor` checks your setup. On Linux and Windows, Go's race detector needs a C compiler, and the card-disputes project needs Postgres from its third chapter on. Everything else needs only Go.

### How it works

1. dojo copies an exercise into its workspace, shows the task and names the file to edit. The workspace is `go-dojo-workspace`, on your Desktop or in your home folder.
2. Change the file in your editor and save it.
3. Press <kbd>Enter</kbd>, or <kbd>w</kbd> once to run the checks on every save. Each ✗ line shows what your code returned and what was expected.
4. If you're stuck, press <kbd>h</kbd> for a hint, <kbd>a</kbd> to work on it with an AI assistant, <kbd>d</kbd> to compare your code with the solution, or <kbd>s</kbd> to put the solution in place. Your own version is saved first.
5. When every check passes, <kbd>Enter</kbd> takes you to the next exercise. You can quit at any time, and `dojo` carries on where you stopped.

| Command | What it does |
| :--- | :--- |
| `dojo` | Carries on with your exercise, or lets you pick a track |
| `dojo auto` | Chooses the next exercise for you, from first steps to a full service |
| `dojo path` | Shows the five stages of that path and where you are |
| `dojo tracks` | Lists every track with your progress |
| `dojo start disputes` | Starts a track, or goes to one exercise by its name |
| `dojo hint`, `diff`, `solution`, `reset` | Help with the current exercise |
| `dojo watch` | Runs the checks whenever you save |
| `dojo book` | Starts the book, like `pnpm start`. With `-dev`, like `pnpm run dev` |
| `dojo install` | Puts the book into your Applications (macOS) |
| `dojo lesson`, `open` | Opens the chapter in your browser, or the exercise in your editor |
| `dojo pair` | Works on it with your AI assistant |
| `dojo run -v` | Runs the checks and shows every failing case |
| `dojo help` | Shows everything else |

### Read and code on one page

<p align="center">
  <img src=".github/assets/dojo-page.png" width="860" alt="A chapter on the left, and the exercise that belongs to it on the right: the task, the Go code, and the checks">
</p>

```bash
pnpm run dev           # starts the book together with dojo, and opens it in your browser
```

That's the only command you need. `pnpm start` does the same with finished pages: it takes longer to start, and then every page opens at once. When a chapter has taught you something you can try, it shows a card: **Your turn**. Click it, and the exercise opens next to the text, at the line you were reading.

- **Nothing to run.** The checks start by themselves when you stop typing. What you write is saved as you go.
- **You always see what's happening.** The corner at the bottom left says what dojo is doing. Click it for the details.
- **It's your own Go.** The code runs on your computer, so it works without the internet. No other device and no website can reach it.
- **Your editor works, too.** The page uses the same files as your workspace. Save in Zed, and the page checks it.
- **47 short exercises have a card so far,** in Part 1 and one chapter of Part 2. The projects and the chapter labs run in the terminal, as below.

On a Mac, `go run -C tools/dojo . install` puts The Go Bible into your Applications. After that, you open it with a click and need no command at all.

### Or use your own editor

You need three things next to each other, and dojo connects them:

| Where | What it's for |
| :--- | :--- |
| Your browser | The chapter: why it works that way |
| Your editor, such as Zed or VS Code | The one file that you change |
| dojo, in the editor's terminal | The task and the checks |

1. In a terminal, run `pnpm run dev` and leave it running.
2. In a second terminal, run `dojo auto` and press <kbd>o</kbd>. Your editor opens with the exercise. You can close this terminal now.
3. In the editor's own terminal, run `dojo watch`.
4. Press <kbd>l</kbd> to read the lesson in your browser. Then change the file and save it. The checks run by themselves.

**In Zed,** you don't have to type step 3. Zed asks once whether you trust the folder. After you say yes, open the command palette (<kbd>Cmd</kbd> <kbd>Shift</kbd> <kbd>P</kbd> on a Mac), choose `task: spawn` and type `dojo`. The menu has four entries: practise, open the lesson, start the book, and work with an AI. dojo writes this menu into its own workspace and doesn't change your Zed settings.

### Work with an AI, and still learn it

<p align="center">
  <img src=".github/assets/dojo-pair.png" width="760" alt="Part of a real session: the assistant asks what the exercise needs, then shows two ways to lock a store with their costs and asks which one to use">
</p>

Press <kbd>a</kbd>, or run `dojo pair`, to bring in the assistant you already use: Claude Code, Codex, Antigravity or Gemini CLI. dojo gives it the exercise, the chapter and one job: to be your pair and not to solve it for you.

- It asks what the exercise needs, in your own words, before any code.
- For each decision it shows two ways that could both work and what each one costs. Then it waits for your choice and your reason.
- It writes only what you decided, and it runs the same checks as you.
- It's told to leave the solutions alone, and dojo refuses its commands for them.

For an assistant inside your editor, run `dojo pair --files`. dojo then writes the task into an `AGENTS.md` in the exercise's folder and keeps it up to date. For another assistant in the terminal, put its command in `DOJO_AGENT`. The assistant sends the exercise and your code to the company behind it.

### What you can train

| Track | What's in it |
| :--- | :--- |
| `basics`, `types`, `collections`, `functions`, `together` | 47 short exercises on the language |
| `disk-usage`, `shift-board` | Two small projects in five steps each: a disk-usage command and a café shift-board API |
| `workshops` | Three longer workshops |
| `interview-core` | 18 chapter labs on subjects such as concurrency, SQL, HTTP, errors and ledgers |
| `disputes` | The card-disputes service in 121 steps, for the Domain-Driven and Event-Driven Go chapters |
| `labs-part-1` to `labs-part-4`, `labs-redis`, `labs-disputes`, `labs-appendix` | The lab at the end of each of the 176 chapters |

**Without the repository:** the site's `/practice` page has a download with the exercises and a smaller runner, `tools/bible`. It doesn't include the chapter labs. To add an exercise, read [`exercises/README.md`](exercises/README.md).

### Checked on every change

```bash
pnpm verify:workshops                    # every exercise: the starter fails readably, the reference passes with -race
go run -C tools/dojo . verify --labs     # every chapter lab: the starter fails, the solution passes with -race
pnpm test                                # tests for the site and its tools
pnpm audit:teaching                      # regenerates the structural review of the chapters
```

## Reading experience

<p align="center">
  <img src=".github/assets/reader-home-dark.png" width="440" alt="The home page: what to read next, progress by part, and the course as a table">
  <img src=".github/assets/reader-stickers-dark.png" width="440" alt="The sticker book: collected stickers and a timeline of Go releases">
</p>

- **Dark by default, light one click away.** The home page shows what to read next, your progress in every part, and the whole course as a table. The choice of theme is remembered and applied before the first paint.
- **Levels named after Go's history.** Your level climbs through Go releases, from the Go 1 compatibility promise (2012) through the self-hosted compiler, modules, generics and iterators to Go 1.27. Each era says what that release changed.
- **A sticker book.** Twenty die-cut stickers for running code, answering quick checks, capturing lab flags, keeping a streak and finishing chapters. Rarer stickers are scalloped or starburst-cut with a holographic foil, and each collected sticker carries a piece of Go history.
- **Reader tools.** Search (⌘K), a contents list that follows you down the chapter, a glossary of about 860 terms with links to the chapters that define them, a bookmark that returns you to the exact spot, focus mode, adjustable text size and a scratchpad for Go. Press `?` for every keyboard shortcut.

## Getting started

Requires Node.js 20+, pnpm and Go 1.27+.

```bash
git clone https://github.com/Oyetomi/golang-bible.git
cd golang-bible
pnpm install
pnpm run dev      # opens the book in your browser, on port 3000 or the next free one
```

### Reading vs. editing

`pnpm run dev` shows your changes at once. It compiles a chapter on its first visit and remembers
it until its text changes, so it is slower than the built site. For reading, use
`pnpm start`: it builds the book when something has changed and serves the
finished pages. Both start dojo, too. `pnpm dev:site` starts the site alone,
without Go.

A running book keeps the build it started with. If you run `pnpm build`
meanwhile, stop the book and start it again. Otherwise its pages become slow or
break.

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
├── tools/dojo/               # dojo: trains the exercises and the lab of every chapter
├── tools/bible/              # the smaller runner in the /practice download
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
