package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/api"
	"meridian/internal/exam"
	"meridian/internal/network/fakenet"
)

var (
	examFor   = flag.Duration("exam", 0, "how long the parts are killed; 0 means a short exam")
	examSeed  = flag.Uint64("seed", 1, "draws the lives of the disputes and the moments of the kills")
	examHasty = flag.Bool("hasty", false, "examine a program that marks its news as sent too early")
)

// An examination is the whole system, the world around it, and somebody who kills.
type examination struct {
	ctx       context.Context
	paper     paper
	seed      uint64
	merchants []string
	callers   map[string][2]*api.ClientWithResponses // by name, one for each copy of the program
	diary     exam.Diary
	net       *cardNetwork
	opening   sync.Mutex
	mail      *mailServer
	victims   []*victim // the database, the broker and two copies of the program
	pool      *pgxpool.Pool

	mu    sync.Mutex
	seen  map[string]exam.Dispute // by payment, as the database had it a moment ago
	pulse []time.Time             // each moment at which a copy of the program could take a request
}

// A kill is one death. It lasts until every part is there again.
type kill struct {
	who      string
	from, to time.Time
}

func TestExam(t *testing.T) {
	if testing.Short() {
		t.Skip("the exam takes a quarter of a minute")
	}
	length := cmp.Or(*examFor, 6*time.Second)
	disputes := int(length / (120 * time.Millisecond))
	x := newExamination(t, length, *examSeed, *examHasty)
	begin := time.Now()
	var lives sync.WaitGroup
	lives.Go(func() {
		for i := range disputes {
			lives.Go(func() { x.life(i) })
			time.Sleep(x.paper.real(length) / time.Duration(disputes))
		}
	})
	kills := x.killInTurn(length)
	lives.Wait()
	end := x.rest(t)
	breaches := exam.Check(end)
	x.report(t, kills, end, breaches, time.Since(begin))
	for i, b := range breaches {
		if i == 10 {
			t.Errorf("and %d more", len(breaches)-i)
			break
		}
		t.Error(b)
	}
	if t.Failed() {
		for _, v := range x.victims {
			t.Logf("the last words of %s:\n%s", v.name, v.lastWords())
		}
	}
}

func newExamination(t *testing.T, length time.Duration, seed uint64, broken bool) *examination {
	t.Helper()
	ctx, stop := context.WithTimeout(context.Background(), 9*time.Minute+*examFor)
	// Not t.TempDir: a killed database needs a moment until the last of it is gone.
	place, err := os.MkdirTemp("", "exam-")
	if err != nil {
		t.Fatal(err)
	}
	base := paper{Began: time.Now().Add(time.Hour), Calm: length + 4*time.Second, Slow: 1} // setClock lets it begin
	x := &examination{
		ctx: ctx, paper: base, seed: seed, merchants: []string{"M-1", "M-2", "M-3", "M-4"},
		callers: map[string][2]*api.ClientWithResponses{}, net: newCardNetwork(base), mail: &mailServer{}, seen: map[string]exam.Dispute{},
	}
	network, mail := httptest.NewServer(x.net), httptest.NewServer(x.mail)

	database, broker, program := base, base, base
	database.Role, database.Address, database.Folder = "database", freeAddress(t), filepath.Join(place, "database")
	broker.Role, broker.Address, broker.Folder = "broker", freeAddress(t), filepath.Join(place, "broker")
	newDatabase(t, database.Folder)
	program.Role, program.Hasty = "program", broken
	program.Database = "postgres://postgres@" + database.Address + "/postgres?sslmode=disable"
	program.Broker, program.Network, program.Mail = "nats://"+broker.Address, network.URL, mail.URL
	tokens := map[string]string{}
	for _, name := range append([]string{"staff"}, x.merchants...) {
		token, entry := newToken(t, name)
		tokens[name], program.Tokens = token, strings.Trim(program.Tokens+","+entry, ",")
	}
	first, second := program, program
	first.Address, second.Address = freeAddress(t), freeAddress(t)
	first.Archive = filepath.Join(place, "archive")
	if err := os.Mkdir(first.Archive, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, token := range tokens {
		x.callers[name] = [2]*api.ClientWithResponses{
			caller(t, "http://"+first.Address, token, &http.Transport{}), caller(t, "http://"+second.Address, token, &http.Transport{}),
		}
	}
	x.victims = []*victim{
		{name: "the database", paper: database}, {name: "the broker", paper: broker},
		{name: "one program", paper: first}, {name: "one program", paper: second},
	}
	var alive sync.WaitGroup
	for _, v := range x.victims {
		v.log = &logbook{}
		alive.Go(func() { v.keepAlive(ctx) })
	}
	pool, err := pgxpool.New(ctx, program.Database)
	if err != nil {
		t.Fatal(err)
	}
	x.pool = pool
	t.Cleanup(func() {
		stop()
		for _, v := range x.victims {
			v.end()
		}
		alive.Wait()
		pool.Close()
		network.Close()
		mail.Close()
		for range 50 {
			if os.RemoveAll(place) == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	soon(t, func() error {
		for _, v := range x.victims[2:] {
			if err := answers(v.paper.Address); err != nil {
				return fmt.Errorf("the system doesn't start: %w\n%s", err, v.log)
			}
		}
		return nil
	})
	x.setClock(t)
	alive.Go(x.watch)
	for _, v := range x.victims[2:] {
		alive.Go(func() { x.feelPulse(v) })
	}
	return x
}

// setClock lets the exam begin. First it kills everything once, to see how long this
// computer needs until all is back, and a slow one gets longer days. Otherwise, it would
// miss deadlines that no program could keep here.
func (x *examination) setClock(t *testing.T) {
	const usual = 500 * time.Millisecond
	k := x.kill(x.victims...)
	took := k.to.Sub(k.from)
	x.paper.Slow = min(max(1, float64(took)/float64(usual)), 8)
	if x.paper.Slow > 1 {
		t.Logf("everything was back after %v, so the exam takes %.1f times as long as on a quick computer", took.Round(time.Millisecond), x.paper.Slow)
	}
	x.paper.Began = time.Now()
	x.net.setClock(x.paper)
	for _, v := range x.victims {
		v.setClock(x.paper)
	}
	x.kill(x.victims[2:]...) // they get their clock when they start
}

var quickClient = http.Client{Timeout: 200 * time.Millisecond}

// answers returns nil when a copy of the program can take requests.
func answers(address string) error {
	res, err := quickClient.Get("http://" + address + "/readyz")
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET /readyz: %s", res.Status)
	}
	return nil
}

// killInTurn kills one part after the other, at moments that nobody can foresee, then all
// of them at once, and so on.
func (x *examination) killInTurn(length time.Duration) (kills []kill) {
	draw := rand.New(rand.NewPCG(x.seed, 1<<32))
	began := time.Now()
	for i := 0; time.Since(began) < x.paper.real(length); i++ {
		time.Sleep(x.paper.real(200*time.Millisecond + draw.N(400*time.Millisecond)))
		if i%5 == 1 { // now and then, the card network does the work, and its answer gets lost
			x.net.Next(fakenet.LoseAnswer())
		}
		if next := i % (len(x.victims) + 1); next < len(x.victims) {
			kills = append(kills, x.kill(x.victims[next]))
		} else {
			kills = append(kills, x.kill(x.victims...))
		}
	}
	return kills
}

func (x *examination) kill(some ...*victim) kill {
	k := kill{who: some[0].name, from: time.Now()}
	if len(some) > 1 {
		k.who = "all at once"
	}
	before := map[*victim]int{}
	for _, v := range some {
		before[v] = v.started()
		v.kill()
	}
	for x.ctx.Err() == nil {
		again := !slices.ContainsFunc(some, func(v *victim) bool { return v.started() == before[v] })
		if again && listens(x.victims[1].paper.Address) && answers(x.victims[2].paper.Address) == nil && answers(x.victims[3].paper.Address) == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	k.to = time.Now()
	return k
}

// feelPulse asks one copy of the program all the time whether it can take a request.
func (x *examination) feelPulse(v *victim) {
	for x.ctx.Err() == nil {
		if answers(v.paper.Address) == nil {
			x.mu.Lock()
			x.pulse = append(x.pulse, time.Now())
			x.mu.Unlock()
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// nobody returns the longest time, around one kill, in which no copy could take a request.
func (x *examination) nobody(k kill) (longest time.Duration) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for i, at := range x.pulse {
		if i > 0 && at.After(k.from) && x.pulse[i-1].Before(k.to) {
			longest = max(longest, at.Sub(x.pulse[i-1]))
		}
	}
	return longest
}

func listens(address string) bool {
	conn, err := net.DialTimeout("tcp", address, 300*time.Millisecond)
	if err != nil {
		return false
	}
	return conn.Close() == nil
}

// report prints what the exam found.
func (x *examination) report(t *testing.T, kills []kill, end exam.End, breaches []exam.Breach, took time.Duration) {
	var s strings.Builder
	answers, ends := map[exam.Answer]int{}, map[string]int{}
	for _, n := range end.Notes {
		answers[n.Answer]++
	}
	for _, d := range end.Disputes {
		ends[d.Status]++
		if d.Round == 2 {
			ends["with a second round"]++
		}
	}
	fmt.Fprintf(&s, "\n%d disputes, %d kills, %.0f seconds\n", len(end.Disputes), len(kills), took.Seconds())
	fmt.Fprintf(&s, "requests: %d yes, %d no, %d without a clear answer\n", answers[exam.Yes], answers[exam.No], answers[exam.Unknown])
	fmt.Fprintf(&s, "ends:     %v\n", ends)
	fmt.Fprintf(&s, "messages: %d in the outbox, %d events in the archive, %d in DEAD\n", len(end.Messages), len(end.Archive), len(end.Dead))
	fmt.Fprintf(&s, "mail:     %d letters, and %d of them came a second time\n\n", len(end.Mail), end.Twice())
	fmt.Fprintf(&s, "%-14s %6s   %-26s %s\n", "killed", "times", "nobody could work, median", "longest")
	for _, who := range []string{"the database", "the broker", "one program", "all at once"} {
		var gaps []time.Duration
		for _, k := range kills {
			if k.who == who {
				gaps = append(gaps, x.nobody(k))
			}
		}
		if len(gaps) > 0 {
			slices.Sort(gaps)
			fmt.Fprintf(&s, "%-14s %6d   %-26v %v\n", who, len(gaps), gaps[len(gaps)/2].Round(time.Millisecond), gaps[len(gaps)-1].Round(time.Millisecond))
		}
	}
	fmt.Fprintln(&s)
	broken := map[string]int{}
	for _, b := range breaches {
		broken[b.Promise]++
	}
	for _, promise := range []string{exam.KeepsWord, exam.NothingNew, exam.Money, exam.Letters, exam.Messages, exam.Board, exam.Deadlines, exam.Network} {
		said := "kept"
		if n := broken[promise]; n > 0 {
			said = fmt.Sprintf("BROKEN %d times", n)
		}
		fmt.Fprintf(&s, "%-50s %s\n", promise, said)
	}
	t.Log(s.String())
}
