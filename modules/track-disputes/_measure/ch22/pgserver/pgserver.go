// Package pgserver runs a PostgreSQL with its normal settings, so that a
// measurement waits for the disk as a real server does.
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

	"github.com/jackc/pgx/v5"

	"meridian/internal/pgtest"
)

// A Server is one private PostgreSQL in a temporary folder.
type Server struct {
	programs, dir, port string
	settings            []string
}

// New makes a server and starts it. Settings look like "wal_sync_method=fsync".
func New(settings ...string) (*Server, error) {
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
	s := &Server{programs, dir, port, settings}
	if err := s.run("initdb", "--pgdata="+s.data(), "--username=postgres", "--auth=trust", "--encoding=UTF8", "--locale=C"); err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	if err := s.start(); err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	return s, nil
}

func (s *Server) data() string { return filepath.Join(s.dir, "data") }

// start returns when the server answers.
func (s *Server) start() error {
	options := "-c listen_addresses=127.0.0.1 -c unix_socket_directories= -p " + s.port
	for _, setting := range s.settings {
		options += " -c " + setting
	}
	return s.run("pg_ctl", "start", "--wait", "--pgdata="+s.data(), "--log="+filepath.Join(s.dir, "log"), "--options="+options)
}

// Close stops the server and removes its folder.
func (s *Server) Close() error {
	return errors.Join(s.run("pg_ctl", "stop", "--wait", "--pgdata="+s.data(), "--mode=fast"), os.RemoveAll(s.dir))
}

// Database makes an empty database and returns its address.
func (s *Server) Database(name string) (string, error) {
	return s.address(name), s.Exec("postgres", "CREATE DATABASE "+name)
}

// Exec runs SQL on a connection of its own.
func (s *Server) Exec(database, sql string) error {
	conn, err := s.Connect(database)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	_, err = conn.Exec(context.Background(), sql)
	return err
}

// Connect opens a connection.
func (s *Server) Connect(database string) (*pgx.Conn, error) {
	return pgx.Connect(context.Background(), s.address(database))
}

func (s *Server) address(database string) string {
	return "postgres://postgres@127.0.0.1:" + s.port + "/" + database + "?sslmode=disable"
}

// run keeps the output in a file: a server that pg_ctl started would keep a pipe
// open.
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
		log, _ := os.ReadFile(filepath.Join(s.dir, "log"))
		return fmt.Errorf("%s: %w\n%s%s", program, err, said, log)
	}
	return nil
}
