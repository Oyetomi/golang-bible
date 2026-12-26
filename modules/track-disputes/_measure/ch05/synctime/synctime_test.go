// Package synctime shows what testing/synctest does with a real connection.
package synctime

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/pgtest"
)

func TestSynctest(t *testing.T) {
	address := pgtest.URL(t)
	outside := time.Now()

	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		t.Logf("the test's clock says %s", began.UTC().Format("2 January 2006, 15:04"))

		time.Sleep(time.Hour)
		t.Logf("sleeping for an hour: %v on the test's clock", time.Since(began).Round(time.Second))

		conn, err := pgx.Connect(context.Background(), address)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close(context.Background())

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		began = time.Now()
		_, err = conn.Exec(ctx, "SELECT pg_sleep(2)")
		t.Logf("a query of 2 seconds with a limit of 0.1 seconds: %v on the test's clock, error %v", time.Since(began), err)
	})
	t.Logf("on your watch, all of that took %v", time.Since(outside).Round(100*time.Millisecond))
}
