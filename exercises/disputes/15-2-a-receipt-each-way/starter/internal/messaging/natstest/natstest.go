// Package natstest runs a real broker inside a test. Nobody has to install or
// start anything, because NATS is a Go program and comes with the module.
package natstest

import (
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
)

// A Server is a broker that only one test uses.
type Server struct {
	URL  string // for messaging.Connect
	t    testing.TB
	opts server.Options
	now  *server.Server
}

// Start runs a broker on a free port. It keeps its files in a folder that
// disappears with the test.
func Start(t testing.TB) *Server {
	t.Helper()
	s := &Server{t: t, opts: server.Options{
		Host: "127.0.0.1", Port: server.RANDOM_PORT,
		JetStream: true, StoreDir: t.TempDir(),
		NoLog: true, NoSigs: true, // a test's Ctrl-C and output are not the broker's
	}}
	s.run()
	s.URL = s.now.ClientURL()
	t.Cleanup(s.Stop)
	return s
}

func (s *Server) run() {
	s.t.Helper()
	opts := s.opts // the server writes in its options
	now, err := server.NewServer(&opts)
	if err != nil {
		s.t.Fatal("natstest:", err)
	}
	now.Start()
	if !now.ReadyForConnections(10 * time.Second) {
		s.t.Fatal("natstest: the broker wasn't ready after 10 seconds")
	}
	s.opts.Port = opts.Port // the same address after a Restart
	s.now = now
}

// Stop ends the broker. Its files stay for a Restart.
func (s *Server) Stop() {
	s.now.Shutdown()
	s.now.WaitForShutdown()
}

// Restart starts the broker again, at the same address and with the same files.
func (s *Server) Restart() { s.run() }
