// Disputesd serves Meridian's disputes over HTTP.
//
//	disputesd token staff
//	disputesd token M-4
//
// makes a token for our staff or for a merchant. It also prints an entry for the
// list DISPUTES_TOKENS, in which the entries are separated by commas. Then
//
//	DISPUTES_TOKENS=staff=9f86... DATABASE_URL=postgres://localhost/disputes NATS_URL=nats://127.0.0.1:4222 disputesd
//
// serves on localhost:8080, or on ADDR. Without DATABASE_URL it keeps disputes in
// memory. They're gone when it stops, and no money is booked. Without NATS_URL
// events travel on an in-memory bus and are lost on restart. When NETWORK_URL is
// set, it also polls the card network's mailbox and passes merchant evidence on.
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
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/ledger"
	"meridian/internal/messaging"
	"meridian/internal/network"
	"meridian/internal/network/pgrecords"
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
		natsURL:     os.Getenv("NATS_URL"),
		tokens:      tokens,
		now:         time.Now,
		log:         slog.Default(),
		networkURL:  os.Getenv("NETWORK_URL"),
		networkKey:  os.Getenv("NETWORK_KEY"),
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
	databaseURL  string              // empty: disputes are kept in memory
	natsURL      string              // empty: events stay on an in-memory bus
	pub          messaging.Publisher // optional override for tests
	tokens       httpapi.Tokens      // who may call
	now          func() time.Time    // the clock
	log          *slog.Logger
	mail         notify.Sender // nil: letters are only written into the log
	networkURL   string        // empty: the card network layer stays off
	networkKey   string        // Bearer key sent to the card network
	networkEvery time.Duration // how often to poll /notices; 0 means 5 seconds
	networkHTTP  *http.Client  // nil: http.DefaultClient
	observe      func(name string, took time.Duration, err error)
}

// run serves disputes on ln until ctx ends. main calls it once. Tests call it many
// times, also at the same moment, so it uses its settings and nothing global.
func run(ctx context.Context, ln net.Listener, s settings) error {
	mem := memstore.New()
	var (
		store    disputes.Store          = mem
		worklist disputes.WorklistReader = mem
		records  network.Records         = network.NewMemoryRecords()
		pool     *pgxpool.Pool
	)
	ping := func(context.Context) error { return nil } // memory always answers
	if s.databaseURL == "" {
		s.log.Warn("DATABASE_URL isn't set: disputes are kept in memory, and a restart loses them")
	} else {
		var err error
		pool, err = openDatabase(ctx, s.databaseURL)
		if err != nil {
			return err // and don't fall back to memory, which would look like it works
		}
		defer pool.Close() // after Shutdown, because running requests still need it
		pg := pgstore.New(pool, book)
		store, worklist, records, ping = pg, pg, pgrecords.New(pool), pool.Ping
		at := pool.Config().ConnConfig
		s.log.Info("disputes are kept in Postgres", "database", at.Database, "host", at.Host)
	}

	pub := s.pub
	var closeCarrier func()
	if pub == nil {
		if s.natsURL == "" {
			s.log.Warn("NATS_URL isn't set: events stay on the local bus, and a restart loses them")
			bus := messaging.NewBus(64)
			pub, closeCarrier = bus, bus.Close
		} else {
			broker, err := messaging.Connect(ctx, s.natsURL, messaging.Options{})
			if err != nil {
				return fmt.Errorf("the broker isn't ready: %w", err)
			}
			pub, closeCarrier = broker, broker.Close
			s.log.Info("events go through NATS", "url", s.natsURL)
		}
	}
	if closeCarrier != nil {
		defer closeCarrier() // runs after srv.Shutdown and wg.Wait finish
	}

	if s.mail == nil {
		s.mail = notify.Log{To: s.log}
	}
	store = telling{Store: store, letters: notify.New(s.mail), log: s.log}

	var bridge *networkBridge
	if s.networkURL != "" {
		bridge = &networkBridge{records: records, now: s.now, log: s.log}
		if pool != nil {
			bridge.onMeridianFault = func(ctx context.Context, d disputes.Dispute) error {
				return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
					return ledger.MeridianPays(ctx, tx, ledger.Round{
						Dispute: string(d.ID()), Number: d.Round(), Merchant: string(d.MerchantID()),
					})
				})
			}
		}
		store = passing{Store: store, bridge: bridge, log: s.log}
	}
	store = publishing{Store: store, pub: pub, now: s.now, log: s.log}

	svc := disputes.NewService(store, s.now)
	app := disputes.NewApp(svc, disputes.AppOptions{
		Observe:    s.observe,
		RetryTries: 3,
		RetryPause: 20 * time.Millisecond,
		Worklist:   worklist,
	})

	var wg sync.WaitGroup
	if bridge != nil {
		client := network.NewClient(s.networkURL, s.networkKey, cmp.Or(s.networkHTTP, http.DefaultClient))
		bridge.svc = svc
		bridge.layer = network.NewLayer(client, bridge.hear, records)
		every := cmp.Or(s.networkEvery, 5*time.Second)
		s.log.Info("polling the card network", "url", s.networkURL, "every", every)
		wg.Go(func() { bridge.collectLoop(ctx, every) })
	}

	mux := http.NewServeMux()
	mux.Handle("/", httpapi.NewApp(app, s.tokens, s.log))
	mux.Handle("GET /readyz", ready(ping, s.log))
	srv := &http.Server{
		Handler:     messaging.Correlate(mux),
		ReadTimeout: 10 * time.Second, // or a client that stalls holds its connection forever
	}
	s.log.Info("disputes are on http://" + ln.Addr().String())
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		wg.Wait()
		return err // it couldn't run, so waiting for a signal makes no sense
	case <-ctx.Done():
	}
	// ctx has ended, and Shutdown would give up at once with it. WithoutCancel
	// keeps what ctx carries but not its end.
	grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	err := srv.Shutdown(grace)
	wg.Wait()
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
	if err := errors.Join(pgstore.Migrate(ctx, pool), pgrecords.Migrate(ctx, pool), ledger.Migrate(ctx, pool)); err != nil {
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
