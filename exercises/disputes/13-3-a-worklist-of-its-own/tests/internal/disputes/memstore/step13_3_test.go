package memstore_test

import (
	"testing"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/storetest"
)

func TestWorklist(t *testing.T) {
	storetest.RunWorklist(t, func(t *testing.T) (disputes.Store, disputes.WorklistReader) {
		s := memstore.New()
		return s, s
	})
}
