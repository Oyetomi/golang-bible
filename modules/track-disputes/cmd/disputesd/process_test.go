package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"meridian/api"
	"meridian/internal/await"
	"meridian/internal/pgtest"
)

// playMain in the environment turns this test program into disputesd.
const playMain = "DISPUTESD_TEST_PLAYS_MAIN"

// TestMain runs before all tests. When a test below starts this same program with
// playMain, it runs the real main and nothing else. So main gets a process of its
// own, with its own environment and exit status, and nothing has to be built twice.
func TestMain(m *testing.M) {
	if os.Getenv(playMain) == "" {
		os.Exit(m.Run())
	}
	go func() { // when the tests are killed, their end of this pipe closes
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(3)
	}()
	main()
}

func TestProcess(t *testing.T) {
	t.Run("what a merchant was told is still there after kill -9 and a new start", func(t *testing.T) {
		t.Parallel()
		staffToken, staffEntry := newToken(t, "staff")
		acmeToken, acmeEntry := newToken(t, "M-4")
		env := []string{"DATABASE_URL=" + pgtest.URL(t), "DISPUTES_TOKENS=" + staffEntry + "," + acmeEntry}

		first := begin(t, env...)
		opened, err := caller(t, first.url, staffToken, nil).OpenDisputeWithResponse(t.Context(), api.NewDispute{
			MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		})
		if err != nil {
			t.Fatal(err)
		}
		if opened.JSON201 == nil {
			t.Fatalf("our staff opened a dispute, and %s; want 201", said(opened))
		}
		id := opened.JSON201.ID
		sent, err := caller(t, first.url, acmeToken, nil).SendEvidenceWithResponse(t.Context(), id, api.Evidence{Text: "courier record"})
		if err != nil {
			t.Fatal(err)
		}
		if sent.JSON200 == nil {
			t.Fatalf("Acme sent evidence, and %s; want 200", said(sent))
		}
		first.end(t, os.Kill)

		second := begin(t, env...)
		read, err := caller(t, second.url, acmeToken, nil).GetDisputeWithResponse(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if read.JSON200 == nil || read.JSON200.Evidence == nil || *read.JSON200.Evidence != "courier record" {
			t.Errorf("Acme's evidence was accepted, the program was killed and started again, and %s; want the evidence", said(read))
		}
	})
	t.Run("after a stop signal it ends with status 0", func(t *testing.T) {
		t.Parallel()
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no signal that asks a program to stop")
		}
		_, entry := newToken(t, "staff")
		p := begin(t, "DATABASE_URL="+pgtest.URL(t), "DISPUTES_TOKENS="+entry)
		if status := p.end(t, syscall.SIGTERM); status != 0 || !strings.Contains(p.log.String(), "stopped") {
			t.Errorf("after the stop signal it ended with status %d and said\n%swant status 0, and the word stopped", status, p.log)
		}
	})
	t.Run("without a list of tokens it ends with status 1 and says how to make one", func(t *testing.T) {
		t.Parallel()
		cmd := disputesd(t)
		text, err := cmd.CombinedOutput()
		if cmd.ProcessState.ExitCode() != 1 || !strings.Contains(string(text), "disputesd token staff") {
			t.Errorf("without DISPUTES_TOKENS it ended with %v and said %q; want status 1, and the command that makes a token", err, text)
		}
	})
}

// disputesd returns a command that will run main in a process of its own. It has
// no settings but the ones in env, whatever the settings of this computer are.
func disputesd(t *testing.T, env ...string) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), playMain+"=yes", "ADDR=127.0.0.1:0", "DATABASE_URL=", "DISPUTES_TOKENS=")
	cmd.Env = append(cmd.Env, env...) // the last value of a name counts
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	return cmd
}

// newToken lets the program make a token, as our staff would.
func newToken(t *testing.T, name string) (token, entry string) {
	t.Helper()
	cmd := disputesd(t)
	cmd.Args = append(cmd.Args, "token", name)
	text, err := cmd.Output()
	lines := strings.Split(string(text), "\n")
	if err != nil || len(lines) < 4 {
		t.Fatalf("disputesd token %s ended with %v and printed %q; want a token and its entry", name, err, text)
	}
	return strings.TrimSpace(lines[1]), strings.TrimSpace(lines[3])
}

// A process is a running disputesd.
type process struct {
	cmd *exec.Cmd
	url string
	log *logbook
}

var address = regexp.MustCompile(`http://127\.0\.0\.1:\d+`)

// begin starts disputesd and returns when it's ready to work.
func begin(t *testing.T, env ...string) *process {
	t.Helper()
	p := &process{cmd: disputesd(t, env...), log: &logbook{}}
	p.cmd.Stdout, p.cmd.Stderr = p.log, p.log
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if p.cmd.ProcessState == nil { // nobody has ended it
			_ = p.cmd.Process.Kill()
			_ = p.cmd.Wait()
		}
	})
	client := http.Client{Timeout: time.Second}
	await.NoError(t, 30*time.Second, func() error {
		if p.url = address.FindString(p.log.String()); p.url == "" {
			return fmt.Errorf("disputesd hasn't said where it answers. It said:\n%s", p.log)
		}
		res, err := client.Get(p.url + "/readyz")
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("GET /readyz answers %s", res.Status)
		}
		return nil
	})
	return p
}

// end sends a signal, waits for the end of the process, and returns its exit status.
func (p *process) end(t *testing.T, signal os.Signal) (status int) {
	t.Helper()
	if err := p.cmd.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	stuck := time.AfterFunc(30*time.Second, func() {
		t.Errorf("30 seconds after %v, disputesd was still there", signal)
		_ = p.cmd.Process.Kill()
	})
	defer stuck.Stop()
	_ = p.cmd.Wait() // the status says how it ended
	return p.cmd.ProcessState.ExitCode()
}
