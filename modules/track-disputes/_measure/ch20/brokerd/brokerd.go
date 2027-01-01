// Package brokerd runs a NATS server in a process of its own, so that a measuring
// program can kill itself and not the broker, or the broker and not itself.
package brokerd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nats-io/nats-server/v2/server"
)

const flag = "run-a-broker"

// Main turns this process into a broker when Start has started it as one. Call it
// first in main.
func Main() {
	if len(os.Args) != 5 || os.Args[1] != flag {
		return
	}
	port, _ := strconv.Atoi(os.Args[3])
	s, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: port,
		JetStream: true, StoreDir: os.Args[2], SyncAlways: os.Args[4] == "always",
		NoLog: true, NoSigs: true,
	})
	Check(err)
	s.Start()
	if !s.ReadyForConnections(20 * time.Second) {
		Check(fmt.Errorf("the broker wasn't ready after 20 seconds"))
	}
	fmt.Println(s.ClientURL())
	// The pipe ends when the program that started us does.
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	s.Shutdown()
	s.WaitForShutdown()
	os.Exit(0)
}

// A Broker is a server in another process.
type Broker struct {
	URL  string
	dir  string
	sync string
	cmd  *exec.Cmd
}

// started keeps every Broker, and with it the pipe that says that we're alive. The
// garbage collector would close the pipe of one that nobody holds on to.
var started []*Broker

// Start starts a broker that keeps its files in dir. With "always" as sync it
// calls fsync before each receipt.
func Start(dir, sync string) *Broker {
	b := &Broker{dir: dir, sync: sync}
	b.run("-1") // any free port
	started = append(started, b)
	return b
}

func (b *Broker) run(port string) {
	self, err := os.Executable()
	Check(err)
	b.cmd = exec.Command(self, flag, b.dir, port, b.sync)
	b.cmd.Stderr = os.Stderr
	_, err = b.cmd.StdinPipe()
	Check(err)
	out, err := b.cmd.StdoutPipe()
	Check(err)
	Check(b.cmd.Start())
	url, err := bufio.NewReader(out).ReadString('\n')
	Check(err)
	b.URL = strings.TrimSpace(url)
}

// Kill ends the broker as "kill -9" does.
func (b *Broker) Kill() {
	Check(b.cmd.Process.Signal(syscall.SIGKILL))
	_ = b.cmd.Wait()
}

// Restart starts it again at the same address with the same files.
func (b *Broker) Restart() { b.run(b.URL[strings.LastIndex(b.URL, ":")+1:]) }

// Check stops the program when err isn't nil. It panics, so that the deferred calls
// of main still run: they stop the broker and PostgreSQL.
func Check(err error) {
	if err != nil {
		panic(err)
	}
}
