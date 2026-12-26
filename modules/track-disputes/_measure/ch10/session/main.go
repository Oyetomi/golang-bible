// Session takes D-1 through both of its rounds with the real disputesctl. The other end
// is the real web layer, with a clock of its own, because all of this is in 2027.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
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
	bin, err := os.MkdirTemp("", "session-")
	check(err)
	defer os.RemoveAll(bin)
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/disputesctl").CombinedOutput(); err != nil {
		log.Fatalf("%s", out)
	}
	ana, anaEntry := httpapi.NewToken("staff")
	acme, acmeEntry := httpapi.NewToken("M-4")
	tokens, err := httpapi.ParseTokens(anaEntry + "," + acmeEntry)
	check(err)
	var now time.Time
	service := disputes.NewService(memstore.New(), func() time.Time { return now })
	server := httptest.NewServer(httpapi.New(service, tokens, slog.New(slog.DiscardHandler)))
	defer server.Close()

	at := func(text string) {
		now, err = time.Parse(time.DateTime, "2027-"+text+":00")
		check(err)
		fmt.Printf("# %s\n", now.Format("2 January, 15:04"))
	}
	do := func(token string, args ...string) {
		shown := make([]string, len(args))
		for i, a := range args {
			if shown[i] = a; strings.Contains(a, " ") {
				shown[i] = `"` + a + `"`
			}
		}
		cmd := exec.Command(filepath.Join(bin, "disputesctl"), args...)
		cmd.Env = append(os.Environ(), "DISPUTES_URL="+server.URL, "DISPUTES_TOKEN="+token)
		out, _ := cmd.CombinedOutput() // a refusal is something we want to see
		fmt.Printf("$ disputesctl %s\n%s\n", strings.Join(shown, " "), out)
	}

	at("03-01 16:20")
	do(ana, "open", "M-4", "P-88", "4250", "USD", "goods_not_recieved")
	do(ana, "open", "M-4", "P-88", "4250", "USD", "goods_not_received", "2027-03-01T09:00:00Z")
	at("03-05 11:00")
	do(acme, "evidence", "D-1", "courier record")
	at("03-24 10:00")
	do(ana, "outcome", "D-1", "won")
	at("04-02 14:30")
	do(ana, "second-round", "D-1", "2027-04-02T09:00:00Z")
	do(ana, "second-round", "D-1", "2027-04-02T09:00:00Z")
	fmt.Println("What Acme sees now:")
	fmt.Println()
	fmt.Println(get(server.URL+"/disputes/D-1", acme))
}

func get(url, token string) string {
	req, err := http.NewRequest("GET", url, nil)
	check(err)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	check(err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	check(err)
	var pretty bytes.Buffer
	check(json.Indent(&pretty, body, "", "  "))
	return pretty.String()
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
