// Wrong tries twenty wrong uses on two versions of the program and says who stops
// each: the compiler, our tests, the types themselves, a store, the database, or
// nobody.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"meridian/internal/pgtest"
)

// An attempt is one piece of code in one program, and what became of it.
type attempt struct {
	pkg     string // such as now07
	code    string
	stopped []string // who objects, the earliest first
	said    string   // in whose words, or what came out when nobody did
}

func main() {
	log.SetFlags(0)
	before := flag.String("before", "", "the folder with the program of chapter 5")
	flag.Parse()

	old, now, insisted := make([]*attempt, len(wrongs)), make([]*attempt, len(wrongs)), make([]*attempt, len(wrongs))
	for i, w := range wrongs {
		old[i] = &attempt{pkg: fmt.Sprintf("before%02d", i+1), code: w.before}
		now[i] = &attempt{pkg: fmt.Sprintf("now%02d", i+1), code: w.now}
		if w.insisted != "" {
			insisted[i] = &attempt{pkg: fmt.Sprintf("insisted%02d", i+1), code: w.insisted}
		}
	}
	try(*before, false, old)
	try(".", true, append(append([]*attempt{}, now...), insisted...))

	fmt.Printf("%-2s  %-58s %-26s %-26s %s\n", "", "wrong use", "chapter 5", "chapter 8", "with one more call")
	count := [3]map[string]int{{}, {}, {}}
	for i, w := range wrongs {
		row := []string{}
		for n, a := range []*attempt{old[i], now[i], insisted[i]} {
			if a == nil {
				row = append(row, "")
				continue
			}
			count[n][a.stopped[0]]++
			row = append(row, strings.Join(a.stopped, ", "))
		}
		fmt.Printf("%2d  %-58s %-26s %-26s %s\n", i+1, w.what, row[0], row[1], row[2])
	}
	fmt.Println()
	for n, name := range []string{"chapter 5", "chapter 8", "with one more call"} {
		fmt.Printf("%-20s", name)
		for _, who := range []string{"compiler", "a test", "the type", "the store", "database", "nobody"} {
			fmt.Printf("  %s %d", who, count[n][who])
		}
		fmt.Println()
	}
	fmt.Print("\nIn their words, or what came out:\n")
	for i, w := range wrongs {
		fmt.Printf("\n%d. %s\n", i+1, w.what)
		for n, a := range []*attempt{old[i], now[i], insisted[i]} {
			if a != nil {
				fmt.Printf("   %-19s %s\n", []string{"chapter 5:", "chapter 8:", "with one more call:"}[n], a.said)
			}
		}
	}
}

// try plants every attempt in the program at dir, as a package of its own.
func try(dir string, isNow bool, all []*attempt) {
	amount, key, id := "AmountCents", "id", "d.ID"
	if isNow {
		amount, key, id = "AmountMinor", "disputes.ID(id)", "d.ID()"
	}
	scene, err := os.ReadFile("measure/wrong/scene.go.txt")
	check(err)
	write(dir, "internal/shortcut/scene/scene.go", strings.NewReplacer("AMOUNT:", amount+":", "KEY", key, "Sprint(ID)", "Sprint("+id+")").Replace(string(scene)))

	var runnable []*attempt
	for i, a := range all {
		if a == nil {
			continue
		}
		if a.code == "" { // an edit of our own code
			mixUp(dir, isNow, a, wrongs[i].edit)
			continue
		}
		write(dir, "internal/shortcut/"+a.pkg+"/"+a.pkg+".go", `package `+a.pkg+`

import (
	"context"
	"fmt"

	"meridian/internal/disputes"
	"meridian/internal/shortcut/scene"
)

var _, _ = fmt.Sprint, disputes.NewService

func Do(ctx context.Context, s scene.Scene) (string, error) {
	`+a.code+`
}
`)
		if out, err := run(dir, nil, "go", "build", "./internal/shortcut/"+a.pkg); err != nil {
			a.stopped, a.said = []string{"compiler"}, complaint(out)
			check(os.RemoveAll(filepath.Join(dir, "internal/shortcut", a.pkg)))
			continue
		}
		runnable = append(runnable, a)
	}

	// Our tests look at the whole program, so also at what was just planted.
	for _, a := range failing(dir, runnable) {
		a.stopped = append(a.stopped, "a test")
	}

	// One program runs all that compiles.
	var code strings.Builder
	code.WriteString("package main\n\nimport (\n\t\"context\"\n\t\"errors\"\n\t\"fmt\"\n\t\"os\"\n\n\t\"github.com/jackc/pgx/v5/pgconn\"\n\n\t\"meridian/internal/shortcut/scene\"\n")
	for _, a := range runnable {
		fmt.Fprintf(&code, "\t%q\n", "meridian/internal/shortcut/"+a.pkg)
	}
	code.WriteString(")\n\nfunc main() {\n\tdo := map[string]func(context.Context, scene.Scene) (string, error){\n")
	for _, a := range runnable {
		fmt.Fprintf(&code, "\t\t%q: %s.Do,\n", a.pkg, a.pkg)
	}
	code.WriteString(`	}[os.Args[1]]
	ctx := context.Background()
	said, err := do(ctx, scene.New(ctx, os.Getenv("DATABASE_URL")))
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		fmt.Printf("database\n%s\n", pg.Message)
	} else if err != nil {
		fmt.Printf("ours\n%v\n", err)
	} else {
		fmt.Printf("nobody\n%s\n", said)
	}
}
`)
	write(dir, "cmd/shortcut/main.go", code.String())
	bin := filepath.Join(os.TempDir(), "shortcut")
	defer os.Remove(bin)
	if out, err := run(dir, nil, "go", "build", "-o", bin, "./cmd/shortcut"); err != nil {
		log.Fatal(out)
	}
	for _, a := range runnable {
		address, remove, err := pgtest.Open(context.Background())
		check(err)
		out, err := run(dir, []string{"DATABASE_URL=" + address}, bin, a.pkg)
		if err != nil {
			log.Fatalf("%s: %v\n%s", a.pkg, err, out)
		}
		check(remove())
		who, said, _ := strings.Cut(strings.TrimSpace(out), "\n")
		a.said = said
		switch {
		case who == "ours" && strings.Contains(said, "in its place"):
			a.stopped = append(a.stopped, "the store")
		case who == "ours":
			a.stopped = append(a.stopped, "the type")
		case who == "database":
			a.stopped = append(a.stopped, "database")
		case len(a.stopped) == 0:
			a.stopped = []string{"nobody"}
		}
	}
}

// failing runs the tests that need no database, and returns the attempts that one of
// them names.
func failing(dir string, planted []*attempt) (named []*attempt) {
	out, _ := run(dir, nil, "go", "test", "./internal/disputes")
	for _, a := range planted {
		if strings.Contains(out, "internal/shortcut/"+a.pkg+"/") {
			named = append(named, a)
		}
	}
	return named
}

// mixUp makes a change in our own code, asks the compiler and the tests, and takes
// it back.
func mixUp(dir string, isNow bool, a *attempt, e *edit) {
	name := filepath.Join(dir, e.file)
	good, err := os.ReadFile(name)
	check(err)
	bad := e.before
	if isNow {
		bad = e.now
	}
	lines := regexp.MustCompile(`(?m)^\s*MerchantID: +(disputes\.MerchantID\()?in\.MerchantID\)?,\n\s*PaymentID: +(disputes\.PaymentID\()?in\.PaymentID\)?,\n`)
	if !lines.Match(good) {
		log.Fatalf("%s doesn't have the two lines any more", name)
	}
	check(os.WriteFile(name, lines.ReplaceAllLiteral(good, []byte("\t\t"+bad)), 0o644))
	defer func() { check(os.WriteFile(name, good, 0o644)) }()
	out, err := run(dir, nil, "go", "build", "./...")
	if err != nil {
		a.stopped, a.said = []string{"compiler"}, complaint(out)
		return
	}
	out, err = run(dir, nil, "go", "test", "./internal/disputes/httpapi")
	if err == nil {
		a.stopped, a.said = []string{"nobody"}, "every test passes"
		return
	}
	a.stopped = []string{"a test"}
	a.said = strings.TrimSpace(regexp.MustCompile(`--- FAIL: \S+/\S+`).FindString(out))
}

func complaint(out string) string {
	lines := bufio.NewScanner(strings.NewReader(out))
	for lines.Scan() {
		if _, text, ok := strings.Cut(lines.Text(), ".go:"); ok {
			return regexp.MustCompile(`^[\d:]+ `).ReplaceAllString(text, "")
		}
	}
	return out
}

func write(dir, name, text string) {
	name = filepath.Join(dir, name)
	check(os.MkdirAll(filepath.Dir(name), 0o755))
	check(os.WriteFile(name, []byte(text), 0o644))
}

func run(dir string, env []string, name string, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, append(os.Environ(), env...), &out, &out
	err := cmd.Run()
	if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
		log.Fatal(err)
	}
	return out.String(), err
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
