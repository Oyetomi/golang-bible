package pgtest

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPgtest(t *testing.T) {
	t.Run("two databases on one server don't see each other's tables", func(t *testing.T) {
		ana, ben := Pool(t), Pool(t)
		for name, pool := range map[string]*pgxpool.Pool{"Ana": ana, "Ben": ben} {
			if _, err := pool.Exec(t.Context(), "CREATE TABLE notes AS SELECT $1::text AS author", name); err != nil {
				t.Fatal(err)
			}
		}
		var author string
		if err := ana.QueryRow(t.Context(), "SELECT string_agg(author, ' and ') FROM notes").Scan(&author); author != "Ana" || err != nil {
			t.Errorf("Ana reads notes by %q and gets the error %v; want only her own", author, err)
		}
	})
	t.Run("a database can be removed while somebody still has a transaction open", func(t *testing.T) {
		pool := Pool(t)
		address, remove, err := Open(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		conn, err := pgx.Connect(t.Context(), address)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(t.Context(), "BEGIN; CREATE TABLE notes (); LOCK TABLE notes"); err != nil {
			t.Fatal(err)
		}
		if err := remove(); err != nil {
			t.Errorf("remove returned the error %v; want none", err)
		}
		if n := schemasOf(t, pool, conn.Config().RuntimeParams["search_path"]); n != 0 {
			t.Error("the database is still there")
		}
	})
	t.Run("a killed test leaves nothing behind", func(t *testing.T) {
		address := killed(t, "")
		folder := address.Query().Get("folder")
		wait(t, "the folder "+folder+" is still there", func() bool {
			_, err := os.Stat(folder)
			return os.IsNotExist(err)
		})
		if conn, err := pgx.Connect(t.Context(), address.String()); err == nil {
			conn.Close(t.Context())
			t.Error("the server of the killed test still answers")
		}
	})
	t.Run("on your own server, a killed test leaves nothing behind either", func(t *testing.T) {
		pool := Pool(t) // plays the part of your server
		if _, err := pool.Exec(t.Context(), "CREATE TABLE yours ()"); err != nil {
			t.Fatal(err)
		}
		address := killed(t, "DISPUTES_TEST_DATABASE_URL="+pool.Config().ConnString())
		schema := address.Query().Get("search_path")
		wait(t, "the schema "+schema+" is still there", func() bool { return schemasOf(t, pool, schema) == 0 })
		if _, err := pool.Exec(t.Context(), "SELECT FROM yours"); err != nil {
			t.Errorf("a table of yours is gone: %v", err)
		}
	})
	t.Run("without PostgreSQL and Docker, one sentence says what to do", func(t *testing.T) {
		t.Setenv("DISPUTES_TEST_DATABASE_URL", "")
		t.Setenv("PATH", t.TempDir())
		defer func(old []string) { places = old }(places)
		places = nil
		_, _, err := start("x")
		if err == nil || !strings.Contains(err.Error(), "install it from https://www.postgresql.org/download/") {
			t.Errorf("start returned the error %v; want one that says where to get PostgreSQL", err)
		}
	})
	t.Run("the newest PostgreSQL wins, and one before 15 is refused", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the pretend programs are shell scripts")
		}
		dir := t.TempDir()
		t.Setenv("PATH", filepath.Join(dir, "14")+string(filepath.ListSeparator)+os.Getenv("PATH"))
		defer func(old []string) { places = old }(places)
		places = []string{filepath.Join(dir, "*")}
		pretend(t, dir, "14", "initdb", "pg_ctl", "postgres")
		if _, err := Programs(); err == nil || !strings.Contains(err.Error(), "14") {
			t.Errorf("with only PostgreSQL 14, Programs returned the error %v; want one that names 14", err)
		}
		pretend(t, dir, "17", "initdb", "pg_ctl", "postgres")
		pretend(t, dir, "18", "postgres") // without the programs that make a server
		if got, err := Programs(); got != filepath.Join(dir, "17") || err != nil {
			t.Errorf("with 14, 17 and half of 18, Programs returned %q, %v; want 17", got, err)
		}
	})
	t.Run("a folder whose guard was killed is swept away, and others stay", func(t *testing.T) {
		gone := exec.Command(os.Args[0], "-test.run=^$")
		if err := gone.Run(); err != nil {
			t.Fatal(err)
		}
		old := filepath.Join(os.TempDir(), fmt.Sprintf("pgtest-%d-1", gone.Process.Pid))
		live := filepath.Join(os.TempDir(), fmt.Sprintf("pgtest-%d-1", os.Getpid()))
		for _, dir := range []string{old, live} {
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(dir)
		}
		sweep()
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Error("the folder of a guard that has ended is still there")
		}
		if _, err := os.Stat(live); err != nil {
			t.Errorf("the folder of a guard that still runs is gone: %v", err)
		}
	})
}

// killed runs TestToBeKilled in a process of its own, kills it the hard way when it
// has a database, and returns the address of that.
func killed(t *testing.T, env string) *url.URL {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestToBeKilled$")
	cmd.Env = append(os.Environ(), "PGTEST_TO_BE_KILLED=yes", env)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	address, err := url.Parse(strings.TrimSpace(line))
	if err != nil || address.Host == "" {
		t.Fatalf("the test to be killed said %q; want the address of its database", line)
	}
	return address
}

func TestToBeKilled(t *testing.T) {
	if os.Getenv("PGTEST_TO_BE_KILLED") == "" {
		t.Skip("another test starts this one")
	}
	pool := Pool(t)
	var data string
	if err := pool.QueryRow(t.Context(), "SHOW data_directory").Scan(&data); err != nil {
		t.Fatal(err)
	}
	fmt.Println(pool.Config().ConnString() + "&folder=" + url.QueryEscape(filepath.Dir(data)))
	select {}
}

func wait(t *testing.T, complaint string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(patience); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(complaint)
		}
	}
}

// pretend makes a folder with programs that only know their version.
func pretend(t *testing.T, dir, version string, programs ...string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(dir, version), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range programs {
		script := "#!/bin/sh\necho '" + name + " (PostgreSQL) " + version + ".1'\n"
		if err := os.WriteFile(filepath.Join(dir, version, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func schemasOf(t *testing.T, pool *pgxpool.Pool, prefix string) (n int) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM pg_namespace WHERE starts_with(nspname, $1)", prefix).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
