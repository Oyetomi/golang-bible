// Package pgserver runs a PostgreSQL with its normal settings, so that a measurement
// waits for the disk as a real server does.
//
// The one that tests get from internal/pgtest never waits for the disk.
package pgserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes/pgstore"
	"meridian/internal/pgtest"
)

// A Server is one private PostgreSQL in a temporary folder.
type Server struct{ programs, dir, port string }

// New makes a server and starts it.
func New() (*Server, error) {
	programs, err := pgtest.Programs()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "measure-pg-")
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	s := &Server{programs, dir, port}
	if err := s.run("initdb", "--pgdata="+s.data(), "--username=postgres", "--auth=trust", "--encoding=UTF8", "--locale=C"); err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	options := "-c listen_addresses=127.0.0.1 -c unix_socket_directories= -p " + port
	if err := s.run("pg_ctl", "start", "--wait", "--pgdata="+s.data(), "--log="+filepath.Join(dir, "log"), "--options="+options); err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	return s, nil
}

// Close stops the server and removes its folder.
func (s *Server) Close() error {
	return errors.Join(s.run("pg_ctl", "stop", "--wait", "--pgdata="+s.data(), "--mode=fast"), os.RemoveAll(s.dir))
}

// Pool returns 10 connections to the server, as cmd/disputesd has. With a trip, every
// question takes that much longer to arrive, as over a network.
func (s *Server) Pool(ctx context.Context, trip time.Duration) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig("postgres://postgres@127.0.0.1:" + s.port + "/postgres?sslmode=disable")
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	if trip > 0 {
		cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := new(net.Dialer).DialContext(ctx, network, addr)
			return farAway{conn, trip}, err
		}
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return pool, pgstore.Migrate(ctx, pool)
}

type farAway struct {
	net.Conn
	trip time.Duration
}

func (c farAway) Write(b []byte) (int, error) {
	time.Sleep(c.trip)
	return c.Conn.Write(b)
}

func (s *Server) data() string { return filepath.Join(s.dir, "data") }

// run keeps the output in a file: a server that pg_ctl started would keep a pipe open.
func (s *Server) run(program string, args ...string) error {
	name := filepath.Join(s.dir, "said")
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.Command(filepath.Join(s.programs, program), args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdout, cmd.Stderr = f, f
	if err := cmd.Run(); err != nil {
		said, _ := os.ReadFile(name)
		return fmt.Errorf("%s: %w\n%s", program, err, said)
	}
	return nil
}
