package memstore_test

import (
	"testing"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/storetest"
)

func TestMemoryStore(t *testing.T) {
	storetest.Run(t, func(*testing.T) disputes.Store { return memstore.New() })
}
