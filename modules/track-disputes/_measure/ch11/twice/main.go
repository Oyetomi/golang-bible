// Twice counts how often one call of Do arrives at a server that does the work and
// then breaks the line. Go itself asks a second time, if the request says that it
// may be repeated and the connection has worked before.
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
)

const calls = 100

func main() {
	for _, key := range []string{"", "88-1042/1"} {
		arrived, failed := count(key)
		what := "without the header"
		if key != "" {
			what = "with Idempotency-Key"
		}
		fmt.Printf("%s:\n  calls of Do      %d\n  requests arrived %d\n  errors returned  %d\n", what, calls, arrived, failed)
	}
}

func count(key string) (arrived, failed int64) {
	var broken atomic.Bool // whether this call's line has been broken already
	var posts atomic.Int64
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			return // only to open the connection
		}
		io.Copy(io.Discard, r.Body)
		posts.Add(1) // the work is done here
		if !broken.Swap(true) {
			panic(http.ErrAbortHandler)
		}
	}))
	server.Start()
	defer server.Close()

	for range calls {
		web := &http.Client{Transport: &http.Transport{}}
		first, err := web.Get(server.URL)
		if err != nil {
			log.Fatal(err)
		}
		io.Copy(io.Discard, first.Body)
		first.Body.Close() // now the connection can be used again

		broken.Store(false)
		req, err := http.NewRequest(http.MethodPost, server.URL, bytes.NewReader([]byte(`{"stmt":"courier record"}`)))
		if err != nil {
			log.Fatal(err)
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		res, err := web.Do(req)
		if err != nil {
			failed++
		} else {
			res.Body.Close()
		}
		web.CloseIdleConnections()
	}
	return posts.Load(), failed
}
