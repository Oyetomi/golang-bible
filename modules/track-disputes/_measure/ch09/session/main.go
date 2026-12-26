// Session runs the real programs of chapter 9 with a Postgres, and gives early credits
// from the command line.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"meridian/internal/disputes/httpapi"
	"meridian/internal/pgtest"
)

func main() {
	log.SetFlags(0)
	bin, err := os.MkdirTemp("", "session-")
	check(err)
	defer os.RemoveAll(bin)
	address, remove, err := pgtest.Open(context.Background())
	check(err)
	defer func() { check(remove()) }()
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/...").CombinedOutput(); err != nil {
		log.Fatalf("%s", out)
	}
	finance, financeEntry := httpapi.NewToken("staff")
	acme, acmeEntry := httpapi.NewToken("M-4")
	url, stop := start(filepath.Join(bin, "disputesd"), address, financeEntry+","+acmeEntry)
	defer stop()

	do := func(token string, args ...string) {
		shown := make([]string, len(args))
		for i, a := range args {
			if shown[i] = a; strings.Contains(a, " ") {
				shown[i] = `"` + a + `"`
			}
		}
		cmd := exec.Command(filepath.Join(bin, "disputesctl"), args...)
		cmd.Env = append(os.Environ(), "DISPUTES_URL="+url, "DISPUTES_TOKEN="+token)
		out, _ := cmd.CombinedOutput() // a refusal is something we want to see
		fmt.Printf("$ disputesctl %s\n%s\n", strings.Join(shown, " "), out)
	}
	do(finance, "open", "M-4", "P-88", "4250", "USD", "goods_not_received")
	fmt.Print("Farah gives 20.00. No answer comes, so Farah sends it again.\n\n")
	do(finance, "credit", "D-1", "F-301", "2000", "USD", "1")
	do(finance, "credit", "D-1", "F-301", "2000", "USD", "1")
	fmt.Print("Tove has looked at version 1 too, a minute before.\n\n")
	do(finance, "credit", "D-1", "F-302", "2000", "USD", "1")
	fmt.Print("Without a version, only the rules decide.\n\n")
	do(finance, "credit", "D-1", "F-302", "3000", "USD")
	do(finance, "credit", "D-1", "F-301", "1000", "USD")

	fmt.Print("The early credits in the JSON that staff get, and in the one that Acme gets:\n\n")
	fmt.Printf("staff: %s\nAcme:  %s\n\n", credits(url, finance), credits(url, acme))
	do(acme, "show", "D-1")
}

// credits reads D-1 and returns the part of the answer that chapter 9 is about.
func credits(url, token string) string {
	req, err := http.NewRequest("GET", url+"/disputes/D-1", nil)
	check(err)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	check(err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	check(err)
	var d struct {
		Credits json.RawMessage `json:"early_credits"`
	}
	check(json.Unmarshal(body, &d))
	return string(d.Credits)
}

func start(program, address, tokens string) (url string, stop func()) {
	cmd := exec.Command(program)
	cmd.Env = append(os.Environ(), "ADDR=127.0.0.1:0", "DATABASE_URL="+address, "DISPUTES_TOKENS="+tokens)
	stderr, err := cmd.StderrPipe()
	check(err)
	check(cmd.Start())
	found := make(chan string, 1)
	go func() {
		for lines := bufio.NewScanner(stderr); lines.Scan(); {
			if i := strings.Index(lines.Text(), "http://"); i >= 0 {
				found <- strings.Fields(lines.Text()[i:])[0]
			}
		}
	}()
	select {
	case url = <-found:
	case <-time.After(30 * time.Second):
		log.Fatal("the program didn't start")
	}
	return url, func() {
		check(cmd.Process.Signal(syscall.SIGTERM))
		check(cmd.Wait())
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
