import { Workbench } from "@/components/dojo/Workbench";

export const metadata = {
  title: "Dojo",
  description: "Read the task, write the Go code and run the checks on one page.",
};

export default function DojoPage() {
  return <Workbench />;
}
