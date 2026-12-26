// Session runs the real programs of chapter 5 and of chapter 8 beside each other,
// with one Postgres, and works with both from the command line.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"meridian/internal/disputes/httpapi"
	"meridian/internal/pgtest"
)

func main() {
	log.SetFlags(0)
	before := flag.String("before", "", "the folder with the program of chapter 5")
	flag.Parse()
	bin, err := os.MkdirTemp("", "session-")
	check(err)
	defer os.RemoveAll(bin)
	address, remove, err := pgtest.Open(context.Background())
	check(err)
	defer func() { check(remove()) }()
	token, entry := httpapi.NewToken("staff")

	old := program{name: "chapter 5", dir: *before, bin: filepath.Join(bin, "old"), token: token}
	old.build()
	old.start(address, entry)
	defer old.stop()
	old.do("open", "M-4", "P-88", "4250", "usd", "goods_not_received")

	now := program{name: "chapter 8", dir: ".", bin: filepath.Join(bin, "now"), token: token}
	now.build()
	now.start(address, entry) // it changes the table, and the old program goes on
	defer now.stop()
	fmt.Println("\nThe program of chapter 8 starts beside it, and changes the table.")
	now.do("show", "D-1")
	now.do("open", "M-4", "P-91", "4250", "usd", "goods_not_received")
	now.do("open", "M-4", "P-89", "4250", "JPY", "goods_not_received")
	now.do("outcome", "D-2", "won")
	now.do("evidence", "D-2", "courier record")
	now.do("outcome", "D-2", "won")
	now.do("outcome", "D-2", "lost")
	fmt.Println("\nA merchant's request still reaches the program of chapter 5.")
	old.do("show", "D-2")
	old.do("evidence", "D-2", "a second letter")
	fmt.Println("\nIts log says:")
	for _, line := range old.logs() {
		if _, text, ok := strings.Cut(line, " ERROR "); ok {
			fmt.Println("  " + text)
		}
	}
	now.do("show", "D-2")
}

// A program is one running disputesd, and the disputesctl that belongs to it.
type program struct {
	name, dir, bin, token, url string

	cmd  *exec.Cmd
	mu   sync.Mutex
	said []string
}

func (p *program) build() {
	check(os.MkdirAll(p.bin, 0o755))
	cmd := exec.Command("go", "build", "-o", p.bin, "./cmd/...")
	cmd.Dir = p.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Fatalf("%s", out)
	}
}

func (p *program) start(address, tokens string) {
	p.cmd = exec.Command(filepath.Join(p.bin, "disputesd"))
	p.cmd.Env = append(os.Environ(), "ADDR=127.0.0.1:0", "DATABASE_URL="+address, "DISPUTES_TOKENS="+tokens)
	stderr, err := p.cmd.StderrPipe()
	check(err)
	check(p.cmd.Start())
	found := make(chan string, 1)
	go func() {
		for lines := bufio.NewScanner(stderr); lines.Scan(); {
			p.mu.Lock()
			p.said = append(p.said, lines.Text())
			p.mu.Unlock()
			if i := strings.Index(lines.Text(), "http://"); i >= 0 {
				found <- strings.Fields(lines.Text()[i:])[0]
			}
		}
	}()
	select {
	case p.url = <-found:
	case <-time.After(30 * time.Second):
		log.Fatalf("%s didn't start: %q", p.name, p.logs())
	}
}

func (p *program) logs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.said...)
}

func (p *program) stop() {
	check(p.cmd.Process.Signal(syscall.SIGTERM))
	check(p.cmd.Wait())
}

// do runs one command against this program and prints both, as a terminal would.
func (p *program) do(args ...string) {
	shown := make([]string, len(args))
	for i, a := range args {
		if shown[i] = a; strings.Contains(a, " ") {
			shown[i] = `"` + a + `"`
		}
	}
	cmd := exec.Command(filepath.Join(p.bin, "disputesctl"), args...)
	cmd.Env = append(os.Environ(), "DISPUTES_URL="+p.url, "DISPUTES_TOKEN="+p.token)
	out, _ := cmd.CombinedOutput() // a refusal is something we want to see
	fmt.Printf("\n(%s) $ disputesctl %s\n%s", p.name, strings.Join(shown, " "), out)
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
