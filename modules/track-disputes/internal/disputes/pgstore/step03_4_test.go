package pgstore_test

import (
	"testing"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/disputes/storetest"
	"meridian/internal/pgtest"
)

func TestPostgresStore(t *testing.T) {
	storetest.Run(t, func(t *testing.T) disputes.Store {
		pool := pgtest.Pool(t)
		if err := pgstore.Migrate(t.Context(), pool); err != nil {
			t.Fatal(err)
		}
		return pgstore.New(pool)
	})
}
