package pgrecords_test

import (
	"testing"
	"time"

	"meridian/internal/network"
	"meridian/internal/network/pgrecords"
	"meridian/internal/pgtest"
)

func TestStore(t *testing.T) {
	pool := pgtest.Pool(t)
	if err := pgrecords.Migrate(t.Context(), pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	// Running Migrate a second time must be a no-op.
	if err := pgrecords.Migrate(t.Context(), pool); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	store := pgrecords.New(pool)
	ref := network.Ref{Case: "88-1042", Round: 1}
	if _, ok, err := store.Find(t.Context(), ref); err != nil || ok {
		t.Fatalf("Find before Keep = (%v, %v); want (false, nil)", ok, err)
	}

	firstAt := time.Date(2027, time.March, 5, 11, 10, 0, 0, time.UTC)
	want := network.PassedOn{Ref: ref, At: firstAt, Receipt: "R-70212"}
	if err := store.Keep(t.Context(), want); err != nil {
		t.Fatalf("Keep: %v", err)
	}

	// A second Keep for the same round changes nothing (keeps original receipt and time).
	later := network.PassedOn{Ref: ref, At: firstAt.Add(time.Hour), Receipt: ""}
	if err := store.Keep(t.Context(), later); err != nil {
		t.Fatalf("second Keep: %v", err)
	}

	got, ok, err := pgrecords.New(pool).Find(t.Context(), ref)
	if err != nil || !ok {
		t.Fatalf("Find after Keep = (%+v, %v, %v); want found", got, ok, err)
	}
	if got != want {
		t.Errorf("Find = %+v; want %+v", got, want)
	}

	// Round 2 of the same case is a separate record.
	ref2 := network.Ref{Case: "88-1042", Round: 2}
	if _, ok, err := store.Find(t.Context(), ref2); err != nil || ok {
		t.Errorf("Find round 2 before Keep = (%v, %v); want (false, nil)", ok, err)
	}
}
