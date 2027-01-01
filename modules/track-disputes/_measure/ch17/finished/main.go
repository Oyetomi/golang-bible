// Finished kills the real program, disputesd, again and again while disputes are being
// opened, and then compares: which disputes are in the database, and which merchants got
// a letter? It does so for two versions of the program:
//
//	go run ./measure/finished <disputesd after chapter 16> <disputesd after chapter 17>
package main

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes/httpapi"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

const copies = 4 // of the program at the same time

var check = brokerd.Check

func main() {
	brokerd.Main()
	kills := flag.Int("kills", 400, "how often each version is killed")
	flag.Parse()
	pg, err := pgserver.New("max_connections=400")
	check(err)
	defer pg.Close()

	// Both at the same time: each has its own database and its own broker.
	results := make([]string, 2)
	var both sync.WaitGroup
	for i, name := range []string{"save, then publish", "with the outbox and the inbox"} {
		both.Go(func() { results[i] = try(name, flag.Arg(i), pg, *kills) })
	}
	both.Wait()
	fmt.Printf("disputesd itself, %d copies, %d kills for each version\n\n", copies, *kills)
	fmt.Printf("%-30s %8s %8s %8s %8s\n", "", "opened", "never", "twice", "unsure")
	fmt.Print(results[0], results[1])
	fmt.Print("\nopened: disputes in the database\nnever:  their merchant never got a letter\n",
		"twice:  their merchant got more than one letter\nunsure: letters that were sent again because nobody knew whether they had left\n")
}

var letter = regexp.MustCompile(`Dispute (D-\d+): answer`)

// A post counts the letters that all copies have written into their logs.
type post struct {
	mu      sync.Mutex
	letters map[string]int
	unsure  int
}

func (p *post) read(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m := letter.FindStringSubmatch(line); m != nil {
		p.letters[m[1]]++
	}
	if strings.Contains(line, "may have left before") {
		p.unsure++
	}
}

func try(name, program string, pg *pgserver.Server, kills int) string {
	ctx := context.Background()
	database, err := pg.Database("finished_" + fmt.Sprint(len(name)))
	check(err)
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	dir, err := os.MkdirTemp("", "finished-")
	check(err)
	defer os.RemoveAll(dir)
	broker := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer broker.Kill()

	token, entry := httpapi.NewToken("staff")
	env := append(os.Environ(), "DATABASE_URL="+database, "NATS_URL="+broker.URL, "DISPUTES_TOKENS="+entry)
	box := &post{letters: map[string]int{}}

	first, _, end := start(program, env, box) // it makes the tables and the streams
	_ = first
	end()
	var all sync.WaitGroup
	for range copies {
		all.Go(func() {
			for range kills / copies {
				url, cmd, end := start(program, env, box)
				stop := make(chan struct{})
				var clients sync.WaitGroup
				clients.Go(func() { openUntil(stop, url, token) })
				time.Sleep(20*time.Millisecond + rand.N(130*time.Millisecond))
				_ = cmd.Process.Kill() // no goodbye
				close(stop)
				clients.Wait()
				end()
			}
		})
	}
	all.Wait()

	// One more start, and now it may work in peace. The broker hands out again what a
	// killed copy had in hand, but only after 30 seconds.
	_, _, end = start(program, env, box)
	time.Sleep(45 * time.Second)
	end()

	rows, err := pool.Query(ctx, `SELECT id FROM disputes`)
	check(err)
	defer rows.Close()
	opened, never, twice := 0, 0, 0
	for rows.Next() {
		var id string
		check(rows.Scan(&id))
		opened++
		switch n := box.letters[id]; {
		case n == 0:
			never++
		case n > 1:
			twice++
		}
	}
	check(rows.Err())
	return fmt.Sprintf("%-30s %8d %8d %8d %8d\n", name, opened, never, twice, box.unsure)
}

// start starts the program and waits until it takes requests. End kills it, unless it's
// dead already, and reads what is left of its log.
func start(program string, env []string, box *post) (url string, cmd *exec.Cmd, end func()) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	check(err)
	address := ln.Addr().String()
	ln.Close()
	cmd = exec.Command(program)
	cmd.Env = append(env[:len(env):len(env)], "ADDR="+address)
	log, err := cmd.StderrPipe()
	check(err)
	check(cmd.Start())
	ready, read := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(read)
		lines, up := bufio.NewScanner(log), false
		for lines.Scan() {
			if !up && strings.Contains(lines.Text(), "disputes are on") {
				up = true
				close(ready)
			}
			box.read(lines.Text())
		}
	}()
	select {
	case <-ready:
	case <-time.After(time.Minute):
		check(fmt.Errorf("%s isn't ready after a minute", program))
	}
	return "http://" + address, cmd, func() {
		_ = cmd.Process.Kill()
		<-read
		_ = cmd.Wait()
	}
}

// openUntil opens one dispute after the other.
func openUntil(stop <-chan struct{}, url, token string) {
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	for {
		select {
		case <-stop:
			return
		default:
		}
		r, err := http.NewRequest("POST", url+"/disputes", bytes.NewBufferString(
			`{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`))
		check(err)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		if answer, err := client.Do(r); err == nil {
			answer.Body.Close()
		}
	}
}
