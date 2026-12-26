// Disputesd serves Meridian's disputes over HTTP.
//
//	ADDR=localhost:8080 go run ./cmd/disputesd
package main

import (
	"cmp"
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

func main() {
	// Ctrl-C sends Interrupt. A platform such as Kubernetes sends SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ln, err := net.Listen("tcp", cmp.Or(os.Getenv("ADDR"), "localhost:8080"))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("disputes are on http://%s", ln.Addr())
	if err := run(ctx, ln); err != nil {
		log.Fatal(err)
	}
	log.Print("stopped")
}

// stopTimeout is how long running requests get after the stop signal. It is
// longer than ReadTimeout, so a client that stalls is cut off before that, and
// shorter than the 30 seconds after which Kubernetes kills a program.
const stopTimeout = 15 * time.Second

// run serves disputes on ln until ctx ends. A test can call it with a listener
// and a context of its own, which is why it's not part of main.
func run(ctx context.Context, ln net.Listener) error {
	// Memory only, so a restart loses every dispute. Chapter 3 fixes that.
	service := disputes.NewService(memstore.New(), time.Now)
	srv := &http.Server{
		Handler:     httpapi.New(service),
		ReadTimeout: 10 * time.Second, // or a client that stalls holds its connection forever
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		return err // it couldn't run, so waiting for a signal makes no sense
	case <-ctx.Done():
	}
	// ctx has ended, and Shutdown would give up at once with it. WithoutCancel
	// keeps what ctx carries but not its end.
	grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	return srv.Shutdown(grace)
}
