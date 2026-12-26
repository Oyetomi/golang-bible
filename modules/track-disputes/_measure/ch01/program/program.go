// Package program builds, starts and stops the real disputesd, the way a person
// does in a terminal. Only the measurements use it.
package program

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// NewDispute is the running example: Acme Coffee's payment P-88.
const NewDispute = `{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received"}`

// Build compiles cmd/disputesd into dir and returns the path of the file.
func Build(dir string) (string, error) {
	bin := filepath.Join(dir, "disputesd")
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/disputesd").CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build: %w\n%s", err, out)
	}
	return bin, nil
}

// A Program is one running disputesd.
type Program struct {
	URL  string // such as http://127.0.0.1:54321
	cmd  *exec.Cmd
	logs *bufio.Scanner
}

// Start runs bin on a port that is free, and returns when GET /healthz says 200.
func Start(bin string) (*Program, error) {
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "ADDR=127.0.0.1:0") // port 0: the system picks a free one
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &Program{cmd: cmd, logs: bufio.NewScanner(stderr)}
	for p.URL == "" && p.logs.Scan() {
		if i := strings.Index(p.logs.Text(), "http://"); i >= 0 {
			p.URL = p.logs.Text()[i:] // the program logs the address it got
		}
	}
	status, _, err := Call(http.DefaultClient, "GET", p.URL+"/healthz", "")
	if err != nil || status != http.StatusOK {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("GET /healthz answered %d (%w)", status, err)
	}
	return p, nil
}

// Stop sends the stop signal and waits until the process has ended. A status
// other than 0 is an error.
func (p *Program) Stop() error {
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	last := ""
	for p.logs.Scan() {
		last = p.logs.Text()
	}
	if err := p.cmd.Wait(); err != nil {
		return err
	}
	if !strings.HasSuffix(last, "stopped") {
		return errors.New("the program ended without saying that it stopped: " + last)
	}
	return nil
}

// Call sends one request and returns the status and the body of the answer.
func Call(client *http.Client, method, url, body string) (int, string, error) {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	return res.StatusCode, strings.TrimSpace(string(answer)), err
}

// Print writes one request and its answer, much like curl shows them.
func Print(w io.Writer, method, path, body string, status int, answer string) {
	fmt.Fprintf(w, "%s %s\n", method, path)
	if body != "" {
		fmt.Fprintln(w, body)
	}
	fmt.Fprintf(w, "=> %d %s\n%s\n\n", status, http.StatusText(status), answer)
}
