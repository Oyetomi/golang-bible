import Link from "next/link";
import { WorkshopJournal } from "@/components/course/WorkshopJournal";
import { chapters } from "@/lib/manifest";
import { readTracks } from "@/lib/practice.mjs";
import { FAILING, PASSING, START } from "@/lib/practice-demo.mjs";
import { ProseEnhancers } from "@/components/ProseEnhancers";

export const metadata = {
  title: "Practice",
  description: "Small Go programs to fix on your own computer, with a runner that shows which rules hold and which don't.",
};

const ARCHIVE = "go-bible-practice.tar.gz";

const COMMANDS = [
  ["start checkout", "Go to an exercise or a track by name. Without a name, continue where you were."],
  ["run", "Check your code. Then press ENTER to check it again."],
  ["hint", "Show one more hint each time."],
  ["diff", "Compare your code with the reference, which is one correct answer."],
  ["solution", "Put the reference in place. Your version is saved first."],
  ["next", "Go to the next exercise."],
  ["reset", "Start this exercise again. Your version is saved first."],
  ["list", "Show every track and exercise, with a mark for the ones you finished."],
  ["doctor", "Check that your computer has what the exercises need."],
];

export default function PracticePage() {
  const { tracks } = readTracks();
  const total = tracks.reduce((sum, track) => sum + track.exercises.length, 0);
  const workshops = tracks.find((track) => track.id === "workshops")?.exercises ?? [];
  return (
    <article className="prose practice-page">
      <p className="practice-kicker">From reading to writing Go</p>
      <h1>Practice on your own computer.</h1>
      <p className="practice-lead">You learn Go by writing it. The practice download holds {total} exercises: small programs that don&apos;t work yet. You fix one in your code editor. A small program called the <strong>runner</strong> then checks it and tells you, in plain words, which rules hold and which don&apos;t.</p>
      <nav className="practice-nav" aria-label="On this page">
        <a href="#get-it">Get it</a>
        <a href="#first-five-minutes">First five minutes</a>
        <a href="#commands">Commands</a>
        <a href="#tracks">Tracks</a>
        {workshops.length > 0 && <a href="#workshops">Workshops</a>}
      </nav>

      <section className="practice-start" aria-labelledby="get-it">
        <h2 id="get-it">Get the practice download</h2>
        <p>One download holds the runner and every exercise. You need a code editor and Go 1.27 or newer. Type <code>go version</code> in a terminal to see what you have. No Go yet? Start with <Link href="/part-1/preflight">the setup lesson</Link>.</p>
        <div className="practice-controls"><a className="practice-primary" href={`/practice/${ARCHIVE}`} download>Download the exercises</a></div>
        <p>Then open a terminal and type these lines. They work on macOS, on Linux and in PowerShell on Windows.</p>
        <Commands lines={["cd ~/Downloads", `tar -xzf ${ARCHIVE}`, "cd go-bible-practice", "go run . start"]} />
        <details><summary>The tar line doesn&apos;t work</summary><p>Your browser may have unpacked the file for you. If you see a folder called <code>go-bible-practice</code>, skip the <code>tar</code> line. If the file now ends in <code>.tar</code>, type <code>tar -xf go-bible-practice.tar</code>. If you saved the file somewhere else, use that folder in the first line.</p></details>
        <details><summary>You already have the golang-bible repository</summary><p>Then you have the exercises too. From the top folder of the repository, type <code>go run -C tools/bible . start</code>, and use <code>go run -C tools/bible .</code> wherever this page says <code>go run .</code></p></details>
        <p className="practice-private"><strong>Everything runs on your computer.</strong> This site can&apos;t see your code, your results or your progress, and it doesn&apos;t grade you.</p>
      </section>

      <h2 id="first-five-minutes">Your first five minutes</h2>
      <ol className="practice-steps">
        <li><strong>Start.</strong> <code>go run . start</code> copies the first exercise into a new folder, <code>my-work</code>. It prints the task, the file to edit and the lesson that explains the idea.
          <Output text={START} />
        </li>
        <li><strong>Run it before you change anything.</strong> Every exercise begins with rules that fail, so this is what you should see.
          <Commands lines={["go run . run"]} />
          <Output text={FAILING} />
        </li>
        <li><strong>Read one ✗ line.</strong> The words after ✗ are the rule. The line below it shows what your function gave back, then the word <em>want</em>, then what it should have given back. Here the name is missing. The part in brackets is the test file and line, in case you want to look.</li>
        <li><strong>Fix it.</strong> Open <code>my-work/basics/01-welcome/welcome.go</code> in your editor, change the function and save the file. If you&apos;re stuck, type <code>h</code> and press ENTER for a hint.</li>
        <li><strong>Run it again.</strong> The runner is still waiting in your terminal, so just press ENTER.
          <Output text={PASSING} />
          Answer the last question in your own words, out loud or on paper. Then type <code>n</code> and press ENTER for the next exercise.
        </li>
      </ol>

      <h2 id="commands">All the commands</h2>
      <p>Type <code>go run .</code> before each of these, inside the <code>go-bible-practice</code> folder.</p>
      <dl className="practice-commands">
        {COMMANDS.map(([command, meaning]) => <div key={command}><dt><code>{command}</code></dt><dd>{meaning}</dd></div>)}
      </dl>
      <p>Your code and your progress are in <code>my-work</code>. To get newer exercises later, unpack the new download in another place and move your <code>my-work</code> folder into it.</p>

      <h2 id="tracks">Every track</h2>
      <p>A track is a group of exercises about one subject. New to Go? Do them in this order, next to the lessons they name. Otherwise start where you like: the name in small letters is what you type after <code>start</code>.</p>
      {tracks.map((track, index) => {
        const lessons = [...new Set(track.exercises.map((exercise) => exercise.lesson.split("#")[0]))];
        const count = track.exercises.length;
        return (
          <section className="practice-track" id={`track-${track.id}`} key={track.id} aria-labelledby={`track-${track.id}-title`}>
            <p className="practice-kicker">Track {index + 1} · {track.kind === "project" ? `one program in ${count} ${count === 1 ? "step" : "steps"}` : `${count} ${count === 1 ? "exercise" : "exercises"}`}</p>
            <h3 id={`track-${track.id}-title`}>{track.title}</h3>
            <p>{track.about}</p>
            <p><code>go run . start {track.id}</code></p>
            <ol>
              {track.exercises.map((exercise) => <li key={exercise.slug}>{exercise.title} <span className="practice-name">{exercise.name}</span></li>)}
            </ol>
            <p className="practice-note">Lessons: {lessons.map((href, i) => (
              <span key={href}>{i > 0 && ", "}<Link href={href}>{chapters.find((chapter) => chapter.href === href)?.title ?? href}</Link></span>
            ))}</p>
          </section>
        );
      })}

      {workshops.length > 0 && <>
        <h2 id="workshops">The workshops, with a notebook</h2>
        <p>A workshop is a larger exercise with rules that must all hold together. Do each one after its lesson. There is no need to do them on the same day. When every rule holds, two more checks are worth your time:</p>
        <ul>
          <li><strong>Add a test of your own</strong> in a new file next to your code, such as <code>extra_test.go</code>. The runner leaves the file alone and shows your test as one more rule.</li>
          <li><strong>Run the tests on one CPU.</strong> From the <code>my-work/workshops</code> folder, type <code>go test -cpu=1 ./02-fanout</code>. The requests still overlap. Can you explain why?</li>
        </ul>
        {workshops.map((workshop, index) => (
          <section className="workshop-brief" id={workshop.name} key={workshop.slug} aria-labelledby={`${workshop.name}-title`}>
            <p className="practice-kicker">Workshop {index + 1} of {workshops.length}</p>
            <h3 id={`${workshop.name}-title`}>{workshop.title}</h3>
            <p className="practice-task">{workshop.task}</p>
            {workshop.example && <p className="workshop-example"><strong>Example:</strong> {workshop.example}</p>}
            <Commands lines={[`go run . start ${workshop.name}`]} />
            <p><Link href={workshop.lesson}>Read the lesson first →</Link></p>
            <WorkshopJournal id={workshop.name} question={workshop.explain} />
          </section>
        ))}
      </>}

      <details className="practice-roadmap">
      <summary>The longer learning path through the book</summary>
      <ol className="engineering-path">
        <li><strong>Get comfortable with small programs.</strong> Read <Link href="/part-1/go-fundamentals">fundamentals</Link> and <Link href="/part-1/intermediate-go">structs, methods and errors</Link>. Do the first tracks above next to them, then the <a href="#checkout">checkout workshop</a>. You don&apos;t need generics, reflection or architecture patterns for this.</li>
        <li><strong>Follow values and work.</strong> Explore <Link href="/part-1/data-semantics">copying and pointers</Link>, <Link href="/part-1/concurrency">concurrency</Link>, <Link href="/part-1/context-package">context</Link> and <Link href="/part-1/testing">testing</Link>. Draw who owns each value and who stops each worker. Then do the <a href="#fanout">fan-out workshop</a>.</li>
        <li><strong>Grow one real system.</strong> Follow <Link href="/track-redis/redis-intro">Build Your Own Redis</Link>. Reproduce each failure before fixing it. Do the <a href="#expiring-store">expiry workshop</a> when you reach TTLs. After Part 3, build a <Link href="/track-disputes/disputes-business">card disputes service</Link>, starting from its first request.</li>
        <li><strong>Make a service operable.</strong> Build the <Link href="/part-1/project-blog-aggregator">blog backend</Link> and <Link href="/part-2/project-cinema-booking">cinema booking service</Link>. Practice <Link href="/part-2/debugging-go">debugging</Link>, <Link href="/part-2/performance-engineering">measurement</Link> and <Link href="/part-2/observability">observability</Link> on those systems.</li>
        <li><strong>Specialize after the foundations hold.</strong> Use fintech, infrastructure and the specialist appendix to deepen a system you can already explain. You can return to the advanced language tools when a concrete problem needs them.</li>
      </ol>
      <section className="practice-method">
        <h2>Use the same loop in every chapter</h2>
        <ol>
          <li><strong>Predict.</strong> Say what changes and what could block before pressing Play or Run.</li>
          <li><strong>Step.</strong> Follow one value or goroutine through the visual. Pause when your prediction disagrees.</li>
          <li><strong>Build.</strong> Close the solution, write the smallest working version, and introduce a deliberate bug.</li>
          <li><strong>Prove and explain.</strong> Write a test that catches that bug. Explain why the fix works. Rebuild the idea later without the page.</li>
        </ol>
      </section>
      </details>
      <ProseEnhancers />
    </article>
  );
}

/** Lines to type in a terminal. */
function Commands({ lines }: { lines: string[] }) {
  return <pre className="model-code" data-language="bash"><code>{lines.join("\n")}</code></pre>;
}

/** What the runner prints. */
function Output({ text }: { text: string }) {
  return (
    <figure className="practice-output">
      <figcaption>What you see</figcaption>
      <pre className="model-code" data-language="text"><code>{text.split("\n").map((line, i) => (
        <span className={/^ *✗/.test(line) ? "is-bad" : /^ *✓/.test(line) ? "is-good" : undefined} key={i}>{line}{"\n"}</span>
      ))}</code></pre>
    </figure>
  );
}
