// Disputesd serves Meridian's disputes over HTTP.
//
//	disputesd token staff
//	disputesd token M-4
//
// makes a token for our staff or for a merchant. It also prints an entry for the
// list DISPUTES_TOKENS, in which the entries are separated by commas. Then
//
//	DISPUTES_TOKENS=staff=9f86... DATABASE_URL=postgres://localhost/disputes disputesd
//
// serves on localhost:8080, or on ADDR. Without DATABASE_URL it keeps disputes in
// memory. They're gone when it stops, and no money is booked.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/ledger"
	"meridian/internal/notify"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "token" {
		token, entry := httpapi.NewToken(os.Args[2])
		fmt.Printf("give this to the caller, and keep no copy:\n  %s\nadd this to DISPUTES_TOKENS:\n  %s\n", token, entry)
		return
	}
	tokens, err := httpapi.ParseTokens(os.Getenv("DISPUTES_TOKENS"))
	if err != nil {
		log.Fatal("DISPUTES_TOKENS: ", err)
	}
	// Ctrl-C sends Interrupt. A platform such as Kubernetes sends SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ln, err := net.Listen("tcp", cmp.Or(os.Getenv("ADDR"), "localhost:8080"))
	if err != nil {
		log.Fatal(err)
	}
	if err := run(ctx, ln, settings{
		databaseURL: os.Getenv("DATABASE_URL"),
		tokens:      tokens,
		now:         time.Now,
		log:         slog.Default(),
	}); err != nil {
		log.Fatal(err)
	}
	log.Print("stopped")
}

// stopTimeout is how long running requests get after the stop signal. It is
// longer than ReadTimeout, so a client that stalls is cut off before that, and
// shorter than the 30 seconds after which Kubernetes kills a program.
const stopTimeout = 15 * time.Second

// settings are everything that can differ between two runs of this program. main
// gets them from the environment and from the computer. A test makes them up.
type settings struct {
	databaseURL string           // empty: disputes are kept in memory
	tokens      httpapi.Tokens   // who may call
	now         func() time.Time // the clock
	log         *slog.Logger
	mail        notify.Sender // nil: letters are only written into the log
}

// run serves disputes on ln until ctx ends. main calls it once. Tests call it many
// times, also at the same moment, so it uses its settings and nothing global.
func run(ctx context.Context, ln net.Listener, s settings) error {
	var store disputes.Store = memstore.New()
	ping := func(context.Context) error { return nil } // memory always answers
	if s.databaseURL == "" {
		s.log.Warn("DATABASE_URL isn't set: disputes are kept in memory, and a restart loses them")
	} else {
		pool, err := openDatabase(ctx, s.databaseURL)
		if err != nil {
			return err // and don't fall back to memory, which would look like it works
		}
		defer pool.Close() // after Shutdown, because running requests still need it
		store, ping = pgstore.New(pool, book), pool.Ping
		at := pool.Config().ConnConfig
		s.log.Info("disputes are kept in Postgres", "database", at.Database, "host", at.Host)
	}

	if s.mail == nil {
		s.mail = notify.Log{To: s.log}
	}
	store = telling{Store: store, letters: notify.New(s.mail), log: s.log}

	mux := http.NewServeMux()
	mux.Handle("/", httpapi.New(disputes.NewService(store, s.now), s.tokens, s.log))
	mux.Handle("GET /readyz", ready(ping, s.log))
	srv := &http.Server{
		Handler:     mux,
		ReadTimeout: 10 * time.Second, // or a client that stalls holds its connection forever
	}
	s.log.Info("disputes are on http://" + ln.Addr().String())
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
	err := srv.Shutdown(grace)
	// A request that is still running now waits for the database. Closing its
	// connection ends its context, and that ends its query.
	return errors.Join(err, srv.Close())
}

// openDatabase connects to Postgres and brings its tables up to date.
func openDatabase(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	// The default depends on the number of CPUs, and Postgres accepts 100 connections
	// in all. Ten for each copy of this program leaves room for several copies, and
	// for a person with psql.
	cfg.MaxConns = 10
	// The pool replaces a connection after an hour. Without this, all of those that
	// were opened together would go together.
	cfg.MaxConnLifetimeJitter = 10 * time.Minute
	// By default an address where nothing answers is tried for as long as the
	// operating system likes.
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	// A program that freezes in the middle of a change would keep its row locked, and
	// everybody else waiting. After ten seconds Postgres ends such a transaction.
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "10s"
	// Whoever waits for a dispute that somebody else is changing hears about it after
	// three seconds. The address can name another limit.
	if cfg.ConnConfig.RuntimeParams["lock_timeout"] == "" {
		cfg.ConnConfig.RuntimeParams["lock_timeout"] = "3s"
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg) // this connects to nothing yet
	if err != nil {
		return nil, err
	}
	// Each part brings its own tables.
	if err := errors.Join(pgstore.Migrate(ctx, pool), ledger.Migrate(ctx, pool)); err != nil {
		pool.Close()
		return nil, fmt.Errorf("the database isn't ready: %w", err)
	}
	return pool, nil
}

// ready says whether this program can do its work: 200, or 503 when the database
// doesn't answer. That isn't the question that GET /healthz answers. A program
// without its database is still alive, and restarting it would mend nothing.
func ready(ping func(context.Context) error, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Whoever asks wants to know now. A database that hangs mustn't make this
		// hang too.
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ping(ctx); err != nil {
			log.Warn("not ready", "err", err)
			http.Error(w, "the database doesn't answer", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}
