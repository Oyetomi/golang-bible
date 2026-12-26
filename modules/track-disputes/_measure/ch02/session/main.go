// Session runs the real disputesctl against the service, with the service's
// clock at 1 March 2027, 09:00. Then it lets callers and services of different
// ages meet.
package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

func main() {
	log.SetFlags(0)
	dir, err := os.MkdirTemp("", "session-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	ctl := filepath.Join(dir, "disputesctl")
	if out, err := exec.Command("go", "build", "-o", ctl, "./cmd/disputesctl").CombinedOutput(); err != nil {
		log.Fatalf("%v\n%s", err, out)
	}
	now := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	service := httptest.NewServer(httpapi.New(disputes.NewService(memstore.New(), func() time.Time { return now })))
	defer service.Close()

	fmt.Print("-- the service is running\n\n")
	run := func(url string, args ...string) {
		cmd := exec.Command(ctl, args...)
		cmd.Env = append(os.Environ(), "DISPUTES_URL="+url)
		out, err := cmd.CombinedOutput()
		text := strings.ReplaceAll(string(out), strings.TrimPrefix(url, "http://"), "localhost:8080")
		fmt.Printf("$ disputesctl %s\n%s", quoted(args), text)
		if err != nil {
			fmt.Printf("(%v)\n", err)
		}
		fmt.Println()
	}
	run(service.URL, "open", "M-4", "P-88", "4250", "USD", "goods_not_received")
	run(service.URL, "evidence", "D-1", "courier record: delivered 20 February, signed for")
	run(service.URL, "evidence", "D-1", "a clearer photo of the signature")
	run(service.URL, "open", "M-4", " ", "0", "USD", "goods_not_received")
	run(service.URL, "open", "M-4", "P-88", "42.50", "USD", "goods_not_received")
	run(service.URL, "show", "D-99")

	fmt.Print("-- a proxy answers in place of the service\n\n")
	run(always(502, "text/html", "<h1>Bad Gateway</h1>"), "show", "D-1")
	run(always(200, "text/html", "<h1>Please log in to the guest network</h1>"), "show", "D-1")

	fmt.Print("-- today's disputesctl, and a service from next year\n\n")
	run(always(200, "application/json", `{"id":"D-1","merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,`+
		`"currency":"USD","reason":"goods_not_received","status":"won","opened_at":"2027-03-01T09:00:00Z",`+
		`"evidence_due_at":"2027-03-08T09:00:00Z","decided_at":"2027-04-02T09:00:00Z"}`), "show", "D-1")

	fmt.Print("-- a caller from next year, which also sends a note, and today's service\n\n")
	body := `{"merchant_id":"M-4","payment_id":"P-88","amount_cents":4250,"currency":"USD","reason":"goods_not_received","note":"second report"}`
	res, err := http.Post(service.URL+"/disputes", "application/json", strings.NewReader(body))
	if err != nil {
		log.Fatal(err)
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(res.Body)
	fmt.Printf("POST /disputes\n%s\n=> %s\n%s", body, res.Status, answer)
	service.Close()

	fmt.Print("\n-- the service is stopped\n\n")
	run(service.URL, "show", "D-1")
}

// always starts a server that gives one answer to everything.
func always(status int, kind, body string) (url string) {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", kind)
		w.WriteHeader(status)
		io.WriteString(w, body)
	})).URL
}

func quoted(args []string) string {
	shown := make([]string, len(args))
	for i, a := range args {
		if shown[i] = a; strings.Contains(a, " ") {
			shown[i] = `"` + a + `"`
		}
	}
	return strings.Join(shown, " ")
}
