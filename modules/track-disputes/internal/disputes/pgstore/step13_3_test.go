package pgstore_test

import (
	"strings"
	"testing"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/disputes/storetest"
)

func TestWorklist(t *testing.T) {
	storetest.RunWorklist(t, func(t *testing.T) (disputes.Store, disputes.WorklistReader) {
		s := pgstore.New(today(t))
		return s, s
	})

	t.Run("partial indexes on open disputes exist in Postgres", func(t *testing.T) {
		pool := today(t)
		for _, want := range []struct {
			name    string
			mustSee []string
		}{
			{"disputes_worklist_open_idx", []string{"merchant_id", "opened_at", "closed_at IS NULL"}},
			{"disputes_worklist_due_idx", []string{"evidence_due_at", "closed_at IS NULL"}},
		} {
			var def string
			err := pool.QueryRow(t.Context(), `SELECT indexdef FROM pg_indexes WHERE indexname = $1`, want.name).Scan(&def)
			if err != nil {
				t.Fatalf("index %s missing: %v", want.name, err)
			}
			for _, sub := range want.mustSee {
				if !strings.Contains(def, sub) {
					t.Errorf("index %s definition %q does not contain %q", want.name, def, sub)
				}
			}
		}
	})
}
