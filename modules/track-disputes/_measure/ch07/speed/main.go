// Speed times one request against each version of the templates.
//
// Both servers run in this process and hold 20 templates. The program asks them
// in turn, one request at a time, so both see the same noise from other programs.
// First it goes over real HTTP on 127.0.0.1, and then it calls the handler
// directly, without a network, to see the code alone.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"measure/layered"
	"measure/plain"
)

const body = `{"title":"Delivery confirmed","text":"The courier delivered this order on [delivered_on] to [address]. The tracking number is [tracking_number]."}`

var requests = []struct{ name, method, path, body string }{
	{"read one", "GET", "/templates/T-10", ""},
	{"change one", "PUT", "/templates/T-10", body},
	{"list all 20", "GET", "/templates", ""},
}

func main() {
	runs := flag.Int("runs", 5, "how many runs")
	each := flag.Int("n", 5000, "requests of each kind to each version in a run")
	flag.Parse()

	handlers := []http.Handler{plain.New(), layered.New()}
	var urls []string
	for _, h := range handlers {
		for range 20 {
			if w := direct(h, "POST", "/templates", body); w.Code != http.StatusCreated {
				log.Fatalf("POST /templates answered %d", w.Code)
			}
		}
		srv := httptest.NewServer(h)
		defer srv.Close()
		urls = append(urls, srv.URL)
	}

	fmt.Printf("microseconds for one request: the median of %d requests in each run,\n", *each)
	fmt.Printf("then the median of %d runs, and the fastest and slowest run\n\n", *runs)
	fmt.Printf("%-32s %26s %26s\n", "", "plain", "layered")
	for _, r := range requests {
		row("over HTTP: "+r.name, *runs, *each, func(version int) {
			req, err := http.NewRequest(r.method, urls[version]+r.path, strings.NewReader(r.body))
			if err != nil {
				log.Fatal(err)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				log.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if res.StatusCode != http.StatusOK {
				log.Fatalf("%s %s answered %d", r.method, r.path, res.StatusCode)
			}
		})
	}
	fmt.Println()
	for _, r := range requests {
		row("handler alone: "+r.name, *runs, *each, func(version int) {
			if w := direct(handlers[version], r.method, r.path, r.body); w.Code != http.StatusOK {
				log.Fatalf("%s %s answered %d", r.method, r.path, w.Code)
			}
		})
	}
	fmt.Println("\npieces of memory that the handler asks for in one request")
	for _, r := range requests {
		var n [2]float64
		for version := range n {
			n[version] = testing.AllocsPerRun(1000, func() { direct(handlers[version], r.method, r.path, r.body) })
		}
		fmt.Printf("%-32s %26.0f %26.0f\n", r.name, n[0], n[1])
	}
}

func direct(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

// row times call for both versions and prints one line.
func row(name string, runs, each int, call func(version int)) {
	for i := range 1000 { // warm up
		call(i % 2)
	}
	var medians [2][]time.Duration
	for range runs {
		var took [2][]time.Duration
		for i := range each {
			for _, version := range [2]int{i % 2, 1 - i%2} { // take turns to go first
				began := time.Now()
				call(version)
				took[version] = append(took[version], time.Since(began))
			}
		}
		for version := range took {
			medians[version] = append(medians[version], median(took[version]))
		}
	}
	fmt.Printf("%-32s", name)
	for _, m := range medians {
		fmt.Printf(" %26s", us(median(m))+" ("+us(slices.Min(m))+" to "+us(slices.Max(m))+")")
	}
	fmt.Println()
}

func median(d []time.Duration) time.Duration {
	s := slices.Sorted(slices.Values(d))
	return s[len(s)/2]
}

func us(d time.Duration) string {
	return strconv.FormatFloat(float64(d.Nanoseconds())/1000, 'f', 2, 64)
}
