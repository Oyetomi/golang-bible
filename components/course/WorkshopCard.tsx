import Link from "next/link";
import { readWorkshop } from "@/lib/practice.mjs";

export function WorkshopCard({ workshop }: { workshop: string }) {
  const { name, title, task, example } = readWorkshop(workshop);
  return (
    <aside className="workshop-card">
      <p className="practice-kicker">Workshop · on your own computer</p>
      <h3>{title}</h3>
      <p className="practice-task">{task}</p>
      {example && <p><strong>Example:</strong> {example}</p>}
      <p>This workshop is part of the practice download. Unpack it, open a terminal in the <code>go-bible-practice</code> folder and type:</p>
      <pre className="model-code" data-language="bash"><code>{`go run . start ${name}`}</code></pre>
      <div className="practice-controls">
        <a className="practice-primary" href="/practice/go-bible-practice.tar.gz" download>Download the exercises</a>
        <Link href={`/practice#${name}`}>How it works, and your notebook →</Link>
      </div>
      <small>The code runs on your computer. This site can&apos;t see it.</small>
    </aside>
  );
}
