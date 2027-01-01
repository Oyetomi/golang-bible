// Fakenetd runs the fake card network on your own computer. The case behind D-17
// lies in its mailbox:
//
//	go run ./internal/network/fakenet/fakenetd
//	curl localhost:8091/notices
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"meridian/internal/network/fakenet"
)

func main() {
	addr := flag.String("addr", "localhost:8091", "where to listen")
	slow := flag.Duration("slow", 0, "how long to wait before each answer")
	fail := flag.Int("fail", 0, "how many requests to answer with 503 at first")
	lose := flag.Int("lose", 0, "how many requests to do after that, without giving the answer")
	twice := flag.Bool("twice", false, "send each notice twice")
	strange := flag.Bool("strange", false, "also send a notice with a reason that nobody knows")
	decide := flag.String("decide", "", "close 88-1042 after -after with this decision (ACQ, ISS or WDR)")
	after := flag.Duration("after", 5*time.Second, "how long to wait before sending -decide")
	flag.Parse()

	now := time.Now()
	office := time.FixedZone("network time", -5*60*60)
	days := 24
	if !now.Before(time.Date(2027, time.April, 1, 5, 0, 0, 0, time.UTC)) {
		days = 20
	}

	fake := fakenet.New(time.Now)
	c := fakenet.Example
	c.RspBy = now.In(office).AddDate(0, 0, days).Format("060102") // matches the network's rulebook for today
	fake.Chargeback(c)
	if *strange {
		c.Ref, c.AcqRef, c.RsnCd = "88-1077", "P-102", "77"
		fake.Chargeback(c)
	}
	if *twice {
		fake.Repeat()
	}
	if *decide != "" {
		go func() {
			time.Sleep(*after)
			fake.Close(fakenet.Example.Ref, "1", *decide)
			log.Printf("closed %s with %s", fakenet.Example.Ref, *decide)
		}()
	}
	for range *fail {
		fake.Next(fakenet.Fail(http.StatusServiceUnavailable, "SYS"))
	}
	for range *lose {
		fake.Next(fakenet.LoseAnswer())
	}

	log.Printf("the fake card network listens on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(*slow)
		log.Printf("%s %s", r.Method, r.URL.Path)
		fake.ServeHTTP(w, r)
	})))
}
