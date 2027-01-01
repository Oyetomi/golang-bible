// Disputesd serves Meridian's disputes over HTTP and runs the notify, network, board,
// chase and archive listeners through a messaging.Router, with OpenTelemetry traces,
// Prometheus night-shift metrics, a circuit breaker and a runtime slow-down switch.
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
// memory. Without NATS_URL events travel on an in-memory bus and are lost on restart.
// When NETWORK_URL is set, it also polls the card network's mailbox and passes
// merchant evidence on through the network listener.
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
	"go.opentelemetry.io/otel/trace"

	"meridian/internal/board"
	"meridian/internal/chase"
	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/inbox"
	"meridian/internal/ledger"
	"meridian/internal/messaging"
	"meridian/internal/network"
	"meridian/internal/network/pgrecords"
	"meridian/internal/notify"
	"meridian/internal/ops"
	"meridian/internal/outbox"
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
		archiveDir:  os.Getenv("ARCHIVE_DIR"),
	}); err != nil {
		log.Fatal(err)
	}
	log.Print("stopped")
}

// stopTimeout is how long running requests and handlers get after the stop signal.
const stopTimeout = 15 * time.Second

// settings are everything that can differ between two runs of this program. main
// gets them from the environment and from the computer. A test makes them up.
type settings struct {
	databaseURL      string              // empty: disputes are kept in memory
	natsURL          string              // empty: events stay on a local bus
	brokerOpts       messaging.Options   // optional broker timings for tests
	outbox           outbox.Options      // optional forwarder timings for tests
	pub              messaging.Publisher // optional publisher override for tests
	routerCount      func(listener string, m messaging.Message, took time.Duration, err error)
	tokens           httpapi.Tokens   // who may call
	now              func() time.Time // the clock
	log              *slog.Logger
	mail             notify.Sender // nil: letters are only written into the log
	networkURL       string        // empty: the card network layer stays off
	networkKey       string        // Bearer key sent to the card network
	networkEvery     time.Duration // how often to poll /notices; 0 means 5 seconds
	boardEdition     int           // which edition of the board to make; 0 means boardEdition
	boardEvery       time.Duration // how often to look whether that one is ready; 0 means 2 seconds
	boardLagWarn     time.Duration // lag threshold before GET /board shows a warning; 0 means 10 seconds
	archiveDir       string        // empty: nobody keeps the events for longer than the broker
	archivePause     time.Duration // how long an event waits for others to share a file; 0 means a second
	archiveEvery     time.Duration // how often to look whether a night has begun; 0 means a minute
	networkPace      time.Duration // optional minimum spacing between outbound network calls
	networkHTTP      *http.Client  // nil: http.DefaultClient
	chaseEvery       time.Duration // how often to look for deadlines; 0 means 10 seconds
	opsEvery         time.Duration // how often to refresh Prometheus gauges; 0 means 5 seconds
	breakerThreshold int           // consecutive card-network availability failures before opening; 0 means 5
	breakerCooldown  time.Duration // how long the breaker stays open before one probe; 0 means 30 seconds
	traces           trace.TracerProvider
	observe          func(name string, took time.Duration, err error)
}

// run serves disputes on ln until ctx ends. main calls it once. Tests call it many
// times, also at the same moment, so it uses its settings and nothing global.
func run(ctx context.Context, ln net.Listener, s settings) error {
	metrics := ops.NewMetrics()
	slowdown := ops.NewSlowdown(s.networkPace)
	breaker := ops.NewCircuitBreaker(ops.BreakerConfig{
		Threshold:  s.breakerThreshold,
		Cooldown:   s.breakerCooldown,
		ShouldTrip: network.TryAgain,
		Now:        s.now,
	})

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
		pool, err = openDatabase(ctx, s.databaseURL, s.traces)
		if err != nil {
			return err // and don't fall back to memory, which would look like it works
		}
		defer pool.Close()                                            // after HTTP and router stop, because running handlers still need it
		pg := pgstore.New(pool, bookAndTell(s.now), writeNews(s.now)) // the change, its money and its news: all, or nothing
		store, worklist, records, ping = pg, pg, pgrecords.New(pool), pool.Ping
		at := pool.Config().ConnConfig
		s.log.Info("disputes are kept in Postgres", "database", at.Database, "host", at.Host)
	}

	var (
		pub     messaging.Publisher = s.pub
		carrier messaging.Carrier
		broker  *messaging.Broker
		// How far an edition of the board has come. The local bus keeps nothing, so there
		// it's always as far as it can be.
		boardDone = func(context.Context, int) (uint64, error) { return 0, nil }
	)
	if s.natsURL == "" {
		s.log.Warn("NATS_URL isn't set: events stay on the local bus, and a restart loses them")
		bus := messaging.NewBus(64)
		carrier = bus
		if pub == nil {
			pub = bus
		}
	} else {
		opts := s.brokerOpts
		if opts.Log == nil {
			opts.Log = s.log
		}
		if opts.TracerProvider == nil {
			opts.TracerProvider = s.traces
		}
		var err error
		broker, err = messaging.Connect(ctx, s.natsURL, opts)
		if err != nil {
			return fmt.Errorf("the broker isn't ready: %w", err)
		}
		carrier = broker
		boardDone = func(ctx context.Context, edition int) (uint64, error) {
			return broker.Done(ctx, board.Listener(edition))
		}
		if pub == nil {
			pub = broker
		}
		s.log.Info("events go through NATS", "url", s.natsURL)
	}

	if s.mail == nil {
		s.mail = notify.Log{To: s.log}
	}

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
			bridge.onPassedOn = tellPassedOn(pool, s.now)
		}
	}

	var keeper *chase.Keeper // nil without a database: then nobody watches the deadlines
	if pool != nil {
		keeper = chase.NewKeeper(pool, giveOrder(s.now))
	}
	if pool == nil {
		// Memory has no transaction, so news can only be sent after the save.
		store = publishing{Store: store, pub: pub, now: s.now, log: s.log}
	}
	svc := disputes.NewService(store, s.now)
	app := disputes.NewApp(svc, disputes.AppOptions{
		Observe:    s.observe,
		RetryTries: 3,
		RetryPause: 20 * time.Millisecond,
		Worklist:   worklist,
	})

	if bridge != nil {
		client := network.NewClient(s.networkURL, s.networkKey, cmp.Or(s.networkHTTP, http.DefaultClient))
		bridge.svc = svc
		bridge.layer = network.NewLayer(client, bridge.hear, records)
	}

	router := messaging.NewRouter(carrier, s.log)
	router.Count = func(listener string, m messaging.Message, took time.Duration, err error) {
		metrics.RecordTurn(listener, classifyOutcome(err), took)
		if s.routerCount != nil {
			s.routerCount(listener, m, took, err)
		}
	}
	registerListeners(router, notify.New(s.mail), bridge, slowdown, breaker, metrics, sendOnce(pool, s.log), svc)
	registerChase(router, keeper, svc, notify.New(s.mail), sendOnce(pool, s.log), s.now, s.log)
	registerPublic(router, pub)
	var overview *staffBoard // nil without a database
	if pool != nil {
		overview = &staffBoard{Board: board.New(pool), mine: cmp.Or(s.boardEdition, boardEdition), done: boardDone, now: s.now, log: s.log}
		if err := overview.listen(ctx, router); err != nil {
			return fmt.Errorf("the board isn't ready: %w", err)
		}
	}
	var keeps *archivist // nil without a folder
	if s.archiveDir != "" {
		if pool == nil || s.natsURL == "" {
			return errors.New("ARCHIVE_DIR needs DATABASE_URL and NATS_URL: only a broker can hand out an event again")
		}
		var err error
		if keeps, err = openArchive(ctx, s, pool, metrics.RecordArchiveDelay); err != nil {
			return fmt.Errorf("the archive isn't ready: %w", err)
		}
		defer keeps.close()
		s.log.Info("events are kept", "folder", s.archiveDir)
	}
	if err := router.Start(ctx); err != nil {
		_ = router.Stop(context.Background())
		return fmt.Errorf("listeners could not start: %w", err)
	}

	ns := &nightShift{
		metrics:   metrics,
		pool:      pool,
		broker:    broker,
		overview:  overview,
		keeps:     keeps,
		breaker:   breaker,
		slowdown:  slowdown,
		now:       s.now,
		log:       s.log,
		warnAfter: s.boardLagWarn,
	}
	if overview != nil {
		overview.notice = ns.boardNoticeHeaders
	}

	bgCtx, stopBG := context.WithCancel(ctx)
	defer stopBG()
	var wg sync.WaitGroup
	wg.Go(func() { ns.poll(bgCtx, s.opsEvery) })
	if bridge != nil {
		every := cmp.Or(s.networkEvery, 5*time.Second)
		s.log.Info("polling the card network", "url", s.networkURL, "every", every)
		wg.Go(func() { bridge.collectLoop(bgCtx, every) })
	}
	if keeper != nil {
		wg.Go(func() { keeper.Run(bgCtx, cmp.Or(s.chaseEvery, 10*time.Second), s.now, s.log) })
	}

	if keeps != nil {
		overview.fill = func(ctx context.Context, edition int) error {
			return keeps.fill(ctx, overview.Board, edition)
		}
		wg.Go(func() { keeps.nights(bgCtx, cmp.Or(s.archiveEvery, time.Minute)) })
	}

	// The forwarder brings the news from the outbox to the listeners. It has a context of
	// its own, because it stops later than the parts that write news.
	forwardCtx, stopForwarding := context.WithCancel(context.WithoutCancel(ctx))
	var forwarding sync.WaitGroup
	defer func() { stopForwarding(); forwarding.Wait() }()
	if pool != nil {
		s.outbox.Log = cmp.Or(s.outbox.Log, s.log)
		if s.outbox.TracerProvider == nil {
			s.outbox.TracerProvider = s.traces
		}
		forwarder := outbox.NewForwarder(pool, pub, s.outbox)
		forwarding.Go(func() { forwarder.Run(forwardCtx) })
		forwarding.Go(func() { tidyInbox(forwardCtx, pool, s.log) })
	}

	mux := http.NewServeMux()
	mux.Handle("/", httpapi.NewApp(app, s.tokens, s.log, httpapi.WithRefuseCount(func(kind disputes.Kind, code string) {
		metrics.RecordRefusal(string(kind), code)
	})))
	if overview != nil {
		wg.Go(func() { overview.change(bgCtx, cmp.Or(s.boardEvery, 2*time.Second)) })
		mux.Handle("GET /board", s.tokens.Staff(overview))
	}
	mux.Handle("GET /metrics", s.tokens.Staff(http.HandlerFunc(ns.serveMetrics)))
	mux.Handle("POST /ops/slowdown", s.tokens.Staff(http.HandlerFunc(ns.serveSlowdown)))
	// /readyz checks Postgres, not NATS: a brief broker restart shouldn't block merchants
	// from submitting evidence before their deadline while the database is healthy.
	mux.Handle("GET /readyz", ready(ping, s.log))
	srv := &http.Server{
		Handler:     ops.TraceMiddleware(s.traces)(messaging.Correlate(mux)),
		ReadTimeout: 10 * time.Second, // or a client that stalls holds its connection forever
	}
	s.log.Info("disputes are on http://" + ln.Addr().String())
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		stopBG()
		wg.Wait()
		stopCtx, cancel := context.WithTimeout(context.Background(), stopTimeout)
		defer cancel()
		stopForwarding()
		forwarding.Wait()
		return errors.Join(err, router.Stop(stopCtx))
	case <-ctx.Done():
	}
	// First the parts that make news: HTTP, the chase, and the questions to the card network. Then the
	// forwarder. News that hasn't left yet stays in the outbox, and leaves after the next
	// start or through another copy. The router comes after that, because it closes the
	// broker, and the database last of all.
	grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	httpErr := srv.Shutdown(grace)
	wg.Wait()
	stopForwarding()
	forwarding.Wait()
	routerErr := router.Stop(grace)
	return errors.Join(httpErr, srv.Close(), routerErr)
}

// openDatabase connects to Postgres and brings its tables up to date.
func openDatabase(ctx context.Context, url string, tp trace.TracerProvider) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	cfg.MaxConnLifetimeJitter = 10 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "10s"
	if cfg.ConnConfig.RuntimeParams["lock_timeout"] == "" {
		cfg.ConnConfig.RuntimeParams["lock_timeout"] = "3s"
	}
	if tp != nil {
		cfg.ConnConfig.Tracer = ops.NewDBTracer(tp)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg) // this connects to nothing yet
	if err != nil {
		return nil, err
	}
	if err := errors.Join(pgstore.Migrate(ctx, pool), pgrecords.Migrate(ctx, pool), ledger.Migrate(ctx, pool), outbox.Migrate(ctx, pool), inbox.Migrate(ctx, pool), board.Migrate(ctx, pool), chase.Migrate(ctx, pool)); err != nil {
		pool.Close()
		return nil, fmt.Errorf("the database isn't ready: %w", err)
	}
	return pool, nil
}

// rememberFor is how long notify remembers which messages it has handled. The broker keeps
// events for 90 days, and until then somebody can have them all delivered again.
const rememberFor = 100 * 24 * time.Hour

// tidyInbox removes old notes, once an hour, until ctx ends.
func tidyInbox(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) {
	hourly := time.NewTicker(time.Hour)
	defer hourly.Stop()
	for {
		select {
		case <-hourly.C:
			if _, err := inbox.Forget(ctx, pool, rememberFor); err != nil {
				log.Warn("inbox: old notes stay for now", "err", err)
			}
		case <-ctx.Done():
			return
		}
	}
}

// ready says whether this program can serve HTTP work: 200, or 503 when the database
// doesn't answer.
func ready(ping func(context.Context) error, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
