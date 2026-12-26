package api_test

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/httpapi"
	"meridian/internal/disputes/memstore"
)

func TestLockedCalls(t *testing.T) {
	t.Run("every call for which the contract wants a token answers 401 without one", func(t *testing.T) {
		contract := readContract(t)
		_, entry := httpapi.NewToken("staff")
		tokens, err := httpapi.ParseTokens(entry)
		if err != nil {
			t.Fatal(err)
		}
		h := httpapi.New(disputes.NewService(memstore.New(), time.Now), tokens, slog.New(slog.DiscardHandler))
		paths, _ := contract.at("paths").value.(map[string]any)
		for path, calls := range paths {
			for method := range calls.(map[string]any) {
				// What a call says about security replaces what the file says at the top.
				locks, _ := contract.at("security").value.([]any)
				if own, there := contract.at("paths", path, method, "security").value.([]any); there {
					locks = own
				}
				res := httptest.NewRecorder()
				h.ServeHTTP(res, httptest.NewRequest(strings.ToUpper(method), strings.Replace(path, "{id}", "D-1", 1), nil))
				if locked := len(locks) > 0; locked != (res.Code == 401) {
					t.Errorf("by the contract, %s %s needs a token: %t. Without one, it answers %d", strings.ToUpper(method), path, locked, res.Code)
				}
			}
		}
	})
}
