// Changes lets the card network change its format in nine ways. For each it asks:
//
//   - How many files have to change until the output is right again, with the layer
//     and without it? Every file is left out once, to be sure that it's needed.
//   - What did the unchanged programs do with the new notices? Did they refuse, go on
//     and get it right, or go on and get it wrong?
//
// Test files aren't counted. Run it in a copy of the system: sh measure.sh 11.
package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const data = "measure/changes/data"

var versions = []string{"with", "without"}

func main() {
	log.SetFlags(0)
	system, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	tmp, err := os.MkdirTemp("", "changes-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmp)

	today := filepath.Join(data, "0-today")
	old := map[string]string{}
	for _, v := range versions {
		old[v] = filepath.Join(tmp, "old-"+v)
		if !build(system, v, old[v]) {
			log.Fatalf("%s doesn't compile", v)
		}
		if out, ok := run(old[v], filepath.Join(today, "notices.json")); !ok || out != read(filepath.Join(today, "want.txt")) {
			log.Fatalf("%s is wrong before any change:\n%s", v, out)
		}
	}

	changes, err := filepath.Glob(filepath.Join(data, "[1-9]-*"))
	if err != nil {
		log.Fatal(err)
	}
	for _, dir := range changes {
		notices := filepath.Join(dir, "notices.json")
		want := read(filepath.Join(today, "want.txt"))
		if _, err := os.Stat(filepath.Join(dir, "want.txt")); err == nil {
			want = read(filepath.Join(dir, "want.txt"))
		}
		fmt.Printf("%s: %s", filepath.Base(dir), read(filepath.Join(dir, "about.txt")))
		for _, v := range versions {
			patch := filepath.Join(system, dir, v+".patch")
			files := touched(patch)
			bin := filepath.Join(tmp, "new-"+v)
			check(system, tmp, v, patch, "", bin, notices, want)
			for _, f := range files {
				if len(files) > 1 && works(system, tmp, v, patch, f, filepath.Join(tmp, "less"), notices, want) {
					log.Fatalf("%s, %s: it works without %s", dir, v, f)
				}
			}
			fmt.Printf("  %-8s %d file(s) %s\n", v, len(files), strings.Join(files, " "))
			right, refused, wrong := unchanged(tmp, old[v], bin, notices)
			fmt.Printf("           before the change: %d right, %d refused, %d wrong\n", right, refused, wrong)
		}
	}
	fmt.Println("\nEvery version prints what it should after its change, and each file was needed.")
}

func check(system, tmp, version, patch, without, bin, notices, want string) {
	if !works(system, tmp, version, patch, without, bin, notices, want) {
		out, _ := run(bin, notices)
		log.Fatalf("%s: still wrong after the change:\n%s\nwant\n%s", patch, out, want)
	}
}

// works applies a patch to a copy of the system, except for one file, and reports
// whether the program then prints what it should.
func works(system, tmp, version, patch, without, bin, notices, want string) bool {
	dir := filepath.Join(tmp, "copy")
	for _, part := range []string{"internal", "measure/with", "measure/without"} {
		if err := os.CopyFS(filepath.Join(dir, part), os.DirFS(filepath.Join(system, part))); err != nil {
			log.Fatal(err)
		}
	}
	defer os.RemoveAll(dir)
	for _, f := range []string{"go.mod", "go.sum"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(read(filepath.Join(system, f))), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	if len(read(patch)) > 0 {
		args := []string{"-C", dir, "apply"}
		if without != "" {
			args = append(args, "--exclude="+without)
		}
		if out, err := exec.Command("git", append(args, patch)...).CombinedOutput(); err != nil {
			log.Fatalf("git apply %s: %v\n%s", patch, err, out)
		}
	}
	os.Remove(bin) // so that a failed build can't leave an old program behind
	if !build(dir, version, bin) {
		return false
	}
	out, ok := run(bin, notices)
	return ok && out == want
}

// unchanged gives each notice alone to the old program and to the new one, and
// compares what they say.
func unchanged(tmp, old, new, notices string) (right, refused, wrong int) {
	var all []jsontext.Value
	if err := json.Unmarshal([]byte(read(notices)), &all); err != nil {
		log.Fatal(err)
	}
	for _, n := range all {
		one := filepath.Join(tmp, "one.json")
		if err := os.WriteFile(one, []byte("["+string(n)+"]"), 0o644); err != nil {
			log.Fatal(err)
		}
		want, ok := run(new, one)
		if !ok {
			log.Fatalf("the changed program refuses %s", n)
		}
		switch got, ok := run(old, one); {
		case !ok:
			refused++
		case got == want:
			right++
		default:
			wrong++
		}
	}
	return right, refused, wrong
}

func build(dir, version, bin string) bool {
	return exec.Command("go", "build", "-C", dir, "-o", bin, "./measure/"+version).Run() == nil
}

// run returns what the program prints, and whether it ended well.
func run(bin, notices string) (string, bool) {
	out, err := exec.Command(bin, notices).Output()
	return string(out), err == nil
}

// touched returns the files that a patch changes.
func touched(patch string) []string {
	var files []string
	for line := range strings.Lines(read(patch)) {
		if name, ok := strings.CutPrefix(line, "+++ b/"); ok {
			files = append(files, strings.TrimSpace(name))
		}
	}
	return files
}

func read(path string) string {
	text, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return string(text)
}
