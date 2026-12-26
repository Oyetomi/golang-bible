import { partGroups, partShort } from "@/lib/manifest";
import { CourseTable, type CourseGroup, type Lesson } from "@/components/home/CourseTable";
import { HomeDesk } from "@/components/home/HomeDesk";
import { lessonFacts } from "@/lib/outline";
import { readTracks } from "@/lib/practice.mjs";

export default function Home() {
  const facts = lessonFacts();
  const groups: CourseGroup[] = partGroups()
    .map((g) => ({
      part: g.part,
      label: partShort(g.part),
      title: g.title,
      subtitle: g.subtitle,
      // A chapter can be in the manifest before its text is written. The page
      // promises only what a reader can open.
      lessons: g.chapters
        .filter((c) => facts[c.slug].minutes > 0)
        .map(
          (c): Lesson => ({
            slug: c.slug,
            title: c.title,
            href: c.href,
            order: c.order,
            kind: c.kind === "sidequest" ? "Sidequest" : c.kind === "workshop" ? "Workshop" : c.type === "project" ? "Build" : null,
            module: c.module,
            minutes: facts[c.slug].minutes,
            tasks: facts[c.slug].tasks,
          }),
        ),
    }))
    .filter((g) => g.lessons.length > 0);
  const exercises = readTracks().tracks.reduce((sum, track) => sum + track.exercises.length, 0);

  return (
    <div className="home">
      <h1 className="visually-hidden">The Go Bible</h1>
      <HomeDesk groups={groups} exercises={exercises} />
      <CourseTable groups={groups} />
    </div>
  );
}
