// Killed counts what is left after kill -9 in the middle of traffic.
//
// Eight clients open disputes and send evidence for them, one after the other, as
// fast as they get answers. Each client writes down what it was told: "201, this
// dispute is D-17", "200, your evidence was kept". At a random moment something is
// killed. Then it starts again, and every promise is checked over HTTP.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"meridian/measure/pgserver"
	"meridian/measure/program"
)

const clients = 8

func main() {
	runs := flag.Int("runs", 10, "how many kills of each kind")
	flag.Parse()
	if err := measure(*runs); err != nil {
		log.Fatal(err)
	}
}

func measure(runs int) error {
	dir, err := os.MkdirTemp("", "measure-killed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	bin, err := program.Build(dir)
	if err != nil {
		return err
	}
	fmt.Printf("%d kills of each kind, %d clients, killed 300 to 700 ms after the traffic began\n\n", runs, clients)
	fmt.Printf("%-46s %9s %9s %9s\n", "", "told", "kept", "lost")

	var all count
	for range runs {
		n, err := memory(bin)
		if err != nil {
			return err
		}
		all.add(n)
	}
	all.print("disputes in memory, disputesd killed")

	for _, kind := range []struct {
		name     string
		settings []string
		server   bool // kill the database server, and not disputesd
	}{
		{"disputes in Postgres, disputesd killed", nil, false},
		{"disputes in Postgres, Postgres killed", nil, true},
		{"the same with synchronous_commit = off", []string{"synchronous_commit=off"}, true},
	} {
		all, err := postgres(bin, runs, kind.settings, kind.server)
		if err != nil {
			return fmt.Errorf("%s: %w", kind.name, err)
		}
		all.print(kind.name)
	}
	return nil
}

func memory(bin string) (count, error) {
	p, err := program.Start(bin, "")
	if err != nil {
		return count{}, err
	}
	book := traffic(p.URL, func() { err = p.Kill() })
	if err != nil {
		return count{}, err
	}
	if p, err = program.Start(bin, ""); err != nil {
		return count{}, err
	}
	n, err := check(p.URL, book)
	return n, errors.Join(err, p.Stop())
}

func postgres(bin string, runs int, settings []string, killServer bool) (all count, err error) {
	server, err := pgserver.New(settings...)
	if err != nil {
		return all, err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	for run := range runs {
		name := fmt.Sprintf("run%d", run)
		address, err := server.Database(name)
		if err != nil {
			return all, err
		}
		p, err := program.Start(bin, address)
		if err != nil {
			return all, err
		}
		var killed error
		book := traffic(p.URL, func() {
			if killServer {
				killed = server.Kill()
			} else {
				killed = p.Kill()
			}
		})
		if killed != nil {
			return all, killed
		}
		if killServer {
			err = server.Start() // disputesd is still running and has to find its way back
		} else {
			p, err = program.Start(bin, address)
		}
		if err != nil {
			return all, err
		}
		if err := waitReady(p.URL); err != nil {
			return all, err
		}
		n, err := check(p.URL, book)
		if err != nil {
			return all, err
		}
		conn, err := server.Connect(name)
		if err != nil {
			return all, err
		}
		err = conn.QueryRow(context.Background(), "SELECT count(*) FROM disputes").Scan(&n.rows)
		if err := errors.Join(err, conn.Close(context.Background()), p.Stop()); err != nil {
			return all, err
		}
		all.add(n)
	}
	return all, nil
}

func waitReady(url string) error {
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if status, _, _ := program.Call(http.DefaultClient, "GET", url+"/readyz", ""); status == 200 {
			return nil
		}
	}
	return errors.New("not ready after 20 seconds")
}

// A promise is what one client was told about one dispute.
type promise struct {
	id, payment string
	evidence    string // empty when nobody said that it was kept
}

// traffic lets the clients work until something is killed, and returns what they
// were told.
func traffic(url string, kill func()) (book []promise) {
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	dead := make(chan struct{})
	for n := range clients {
		wg.Go(func() {
			client := &http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second}
			defer client.CloseIdleConnections()
			for i := 0; ; i++ {
				select {
				case <-dead:
					return
				default:
				}
				payment := fmt.Sprintf("P-%d-%d", n, i)
				status, answer, err := program.Call(client, "POST", url+"/disputes", strings.Replace(program.NewDispute, "P-88", payment, 1))
				if err != nil || status != 201 {
					return
				}
				var d struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal([]byte(answer), &d); err != nil {
					log.Fatal(err)
				}
				told := promise{id: d.ID, payment: payment}
				text := "courier record for " + payment
				status, _, err = program.Call(client, "POST", url+"/disputes/"+d.ID+"/evidence", `{"text":"`+text+`"}`)
				if err == nil && status == 200 {
					told.evidence = text
				}
				mu.Lock()
				book = append(book, told)
				mu.Unlock()
				if err != nil || status != 200 {
					return
				}
			}
		})
	}
	time.Sleep(300*time.Millisecond + rand.N(400*time.Millisecond))
	kill()
	close(dead)
	wg.Wait()
	return book
}

type count struct{ disputes, disputesKept, evidence, evidenceKept, rows int }

func (c *count) add(n count) {
	c.disputes += n.disputes
	c.disputesKept += n.disputesKept
	c.evidence += n.evidence
	c.evidenceKept += n.evidenceKept
	c.rows += n.rows
}

func (c count) print(name string) {
	fmt.Println(name)
	fmt.Printf("  %-44s %9d %9d %9d\n", "disputes that a client was told about", c.disputes, c.disputesKept, c.disputes-c.disputesKept)
	fmt.Printf("  %-44s %9d %9d %9d\n", "evidence that a client was told was kept", c.evidence, c.evidenceKept, c.evidence-c.evidenceKept)
	if extra := c.rows - c.disputesKept; extra > 0 {
		fmt.Printf("  %-44s %9s %9d\n", "disputes there that nobody was told about", "", extra)
	}
}

// check asks for every dispute in the book.
func check(url string, book []promise) (n count, err error) {
	for _, told := range book {
		n.disputes++
		if told.evidence != "" {
			n.evidence++
		}
		status, answer, err := program.Call(http.DefaultClient, "GET", url+"/disputes/"+told.id, "")
		if err != nil {
			return n, err
		}
		if status == 404 {
			continue
		}
		var d struct {
			Payment  string `json:"payment_id"`
			Evidence string `json:"evidence"`
		}
		if err := json.Unmarshal([]byte(answer), &d); err != nil || status != 200 || d.Payment != told.payment {
			return n, fmt.Errorf("GET %s answered %d %s; want payment %s", told.id, status, answer, told.payment)
		}
		n.disputesKept++
		if told.evidence != "" && d.Evidence == told.evidence {
			n.evidenceKept++
		}
	}
	return n, nil
}
