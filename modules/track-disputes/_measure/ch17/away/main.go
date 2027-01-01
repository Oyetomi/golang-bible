// Away opens D-17 with the real program while the broker is down, and shows the outbox
// before and after the broker is back.
package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/disputes/httpapi"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

var check = brokerd.Check

func main() {
	brokerd.Main()
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "away-")
	check(err)
	defer os.RemoveAll(dir)
	program := filepath.Join(dir, "disputesd")
	if out, err := exec.Command("go", "build", "-o", program, "./cmd/disputesd").CombinedOutput(); err != nil {
		check(fmt.Errorf("%w: %s", err, out))
	}
	pg, err := pgserver.New()
	check(err)
	defer pg.Close()
	database, err := pg.Database("away")
	check(err)
	broker := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer broker.Kill()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	check(err)
	address := ln.Addr().String()
	ln.Close()
	token, entry := httpapi.NewToken("staff")
	cmd := exec.Command(program)
	cmd.Env = append(os.Environ(), "DATABASE_URL="+database, "NATS_URL="+broker.URL, "DISPUTES_TOKENS="+entry, "ADDR="+address)
	log, err := cmd.StderrPipe()
	check(err)
	check(cmd.Start())
	defer cmd.Process.Kill()
	lines := make(chan string, 1000)
	go func() {
		for s := bufio.NewScanner(log); s.Scan(); {
			lines <- s.Text()
		}
	}()
	until := func(text string) string {
		for late := time.After(time.Minute); ; {
			select {
			case line := <-lines:
				if strings.Contains(line, text) {
					return line
				}
			case <-late:
				check(fmt.Errorf("a minute, and no line with %q", text))
			}
		}
	}
	until("disputes are on")
	db, err := pgx.Connect(ctx, database)
	check(err)
	defer db.Close(ctx)
	_, err = db.Exec(ctx, `SELECT setval('dispute_numbers', 16)`)
	check(err)
	outbox := func() {
		rows, err := db.Query(ctx, `SELECT about, subject, refused, sent_at IS NOT NULL FROM outbox ORDER BY position`)
		check(err)
		defer rows.Close()
		fmt.Printf("  %-6s %-31s %-8s %s\n", "about", "subject", "refused", "left")
		for rows.Next() {
			var about, subject string
			var refused int
			var left bool
			check(rows.Scan(&about, &subject, &refused, &left))
			fmt.Printf("  %-6s %-31s %-8d %v\n", about, subject, refused, left)
		}
		check(rows.Err())
	}

	broker.Kill()
	fmt.Println("the broker is down")
	r, err := http.NewRequest("POST", "http://"+address+"/disputes", bytes.NewBufferString(
		`{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`))
	check(err)
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	began := time.Now()
	answer, err := http.DefaultClient.Do(r)
	check(err)
	answer.Body.Close()
	fmt.Printf("POST /disputes: %s after %d ms\n", answer.Status, time.Since(began).Milliseconds())
	time.Sleep(12 * time.Second)
	fmt.Println("the outbox, 12 seconds later:")
	outbox()

	broker.Restart()
	fmt.Println("the broker is back")
	line := until("a letter that nobody sends yet")
	fmt.Println("letter:", regexp.MustCompile(`subject="([^"]*)"`).FindStringSubmatch(line)[1])
	time.Sleep(time.Second)
	outbox()
}
