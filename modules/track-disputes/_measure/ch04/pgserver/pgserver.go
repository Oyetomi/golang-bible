// Package pgserver runs a PostgreSQL with its normal settings, so that a
// measurement can wait for the disk as a real server does, and can break it.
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
	"strconv"
	"strings"
	"syscall"
	"time"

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
	if err := s.Start(); err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	return s, nil
}

func (s *Server) data() string { return filepath.Join(s.dir, "data") }

// Start starts the server, also after Kill. Then PostgreSQL first repeats what is
// in its log. Start returns when it answers.
func (s *Server) Start() error {
	options := "-c listen_addresses=127.0.0.1 -c unix_socket_directories= -p " + s.port
	for _, setting := range s.settings {
		options += " -c " + setting
	}
	return s.run("pg_ctl", "start", "--wait", "--pgdata="+s.data(), "--log="+filepath.Join(s.dir, "log"), "--options="+options)
}

// Kill ends the server and all its helpers with kill -9, as one blow. None of them
// can write anything any more.
func (s *Server) Kill() error {
	text, err := os.ReadFile(filepath.Join(s.data(), "postmaster.pid"))
	if err != nil {
		return err
	}
	first, _, _ := strings.Cut(string(text), "\n")
	main, err := strconv.Atoi(first)
	if err != nil {
		return err
	}
	out, err := exec.Command("pgrep", "-P", first).Output()
	if err != nil {
		return fmt.Errorf("pgrep: %w", err)
	}
	pids := []int{main}
	for _, field := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			return err
		}
		pids = append(pids, pid)
	}
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGKILL) // one of them may just have ended
	}
	for syscall.Kill(main, 0) == nil {
		time.Sleep(time.Millisecond)
	}
	return nil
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

// WAL returns what PostgreSQL wrote in its write-ahead log between two positions,
// one line for each record.
func (s *Server) WAL(from, to string) (string, error) {
	out, err := exec.Command(filepath.Join(s.programs, "pg_waldump"), "--path="+filepath.Join(s.data(), "pg_wal"), "--start="+from, "--end="+to).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("pg_waldump: %w: %s", err, out)
	}
	return string(out), nil
}

// File returns what is on the disk now, by its name inside the server's folder.
func (s *Server) File(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.data(), name))
}

// Said returns the server's own log of messages.
func (s *Server) Said() (string, error) {
	text, err := os.ReadFile(filepath.Join(s.dir, "log"))
	return string(text), err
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
