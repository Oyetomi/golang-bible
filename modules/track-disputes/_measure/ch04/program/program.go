// Package program builds, starts, stops and kills the real disputesd, the way a
// person does in a terminal. Only the measurements use it.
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
	"sync"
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
	URL string // such as http://127.0.0.1:54321
	cmd *exec.Cmd

	mu   sync.Mutex
	logs []string
	end  chan struct{} // closed when the program has ended its log
}

// Start runs bin on a port that is free, and returns when GET /healthz says 200.
// databaseURL can be empty. tokens is the list that ParseTokens reads.
func Start(bin, databaseURL, tokens string) (*Program, error) {
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "ADDR=127.0.0.1:0", "DATABASE_URL="+databaseURL, "DISPUTES_TOKENS="+tokens) // port 0: any free one
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &Program{cmd: cmd, end: make(chan struct{})}
	found := make(chan string, 1)
	go func() {
		defer close(p.end)
		for logs := bufio.NewScanner(stderr); logs.Scan(); {
			p.mu.Lock()
			p.logs = append(p.logs, logs.Text())
			p.mu.Unlock()
			if i := strings.Index(logs.Text(), "http://"); i >= 0 {
				select {
				case found <- logs.Text()[i:]: // the program logs the address it got
				default:
				}
			}
		}
	}()
	select {
	case p.URL = <-found:
	case <-p.end:
		_ = cmd.Wait()
		return nil, fmt.Errorf("the program ended: %s", strings.Join(p.Logs(), "\n"))
	}
	status, _, err := Call(http.DefaultClient, "", "GET", p.URL+"/healthz", "")
	if err != nil || status != http.StatusOK {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("GET /healthz answered %d (%w)", status, err)
	}
	return p, nil
}

// Logs returns what the program has logged so far.
func (p *Program) Logs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.logs...)
}

// Stop sends the stop signal and waits until the process has ended. A status
// other than 0 is an error.
func (p *Program) Stop() error {
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	<-p.end
	if err := p.cmd.Wait(); err != nil {
		return err
	}
	if logs := p.Logs(); !strings.HasSuffix(logs[len(logs)-1], "stopped") {
		return errors.New("the program ended without saying that it stopped: " + logs[len(logs)-1])
	}
	return nil
}

// Kill is kill -9. The program gets no chance to do anything.
func (p *Program) Kill() error {
	if err := p.cmd.Process.Kill(); err != nil {
		return err
	}
	<-p.end
	_ = p.cmd.Wait() // it reports the kill as an error
	return nil
}

// Call sends one request and returns the status and the body of the answer. token
// can be empty.
func Call(client *http.Client, token, method, url, body string) (int, string, error) {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	return res.StatusCode, strings.TrimSpace(string(answer)), err
}

// Print writes one request and its answer, much like curl shows them. who stands in
// the place of the token.
func Print(w io.Writer, who, method, path, body string, status int, answer string) {
	fmt.Fprintf(w, "%s %s\n", method, path)
	if who != "" {
		fmt.Fprintf(w, "Authorization: Bearer <%s>\n", who)
	}
	if body != "" {
		fmt.Fprintln(w, body)
	}
	fmt.Fprintf(w, "=> %d %s\n", status, http.StatusText(status))
	if answer != "" {
		fmt.Fprintln(w, answer)
	}
	fmt.Fprintln(w)
}
