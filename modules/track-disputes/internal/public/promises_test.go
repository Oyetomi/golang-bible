package public_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"meridian/internal/compat"
	"meridian/internal/messaging"
	"meridian/internal/public"
)

// Every event that we've promised, as we'd send it today.
var promised = []messaging.Event{
	public.DisputeOpenedV1{DisputeID: "D-17", MerchantID: "M-4", Round: 1, AmountCents: 4250, Currency: "USD", AnswerBefore: due},
	public.DisputeOpenedV2{DisputeID: "D-17", MerchantID: "M-4", Round: 1, Amount: public.Money{Minor: 4250, Currency: "USD"}, AnswerBefore: due},
	public.DisputeClosedV1{DisputeID: "D-17", MerchantID: "M-4", Round: 1, MerchantKeepsMoney: true, How: "won"},
}

// The files in testdata are what others have read so far. They only grow: a field may join,
// and none may change or go.
func TestPromises(t *testing.T) {
	files, err := filepath.Glob("testdata/*.json")
	if err != nil || len(files) < len(promised) {
		t.Fatalf("testdata has %d examples, err=%v; want one for each of %d events", len(files), err, len(promised))
	}
	for _, e := range promised {
		name := strings.TrimPrefix(e.EventName(), "public.")
		t.Run(name, func(t *testing.T) {
			saved, err := os.ReadFile("testdata/" + name + ".json")
			if err != nil {
				t.Fatalf("no example of what others read: %v", err)
			}
			today, err := json.Marshal(e)
			if err != nil {
				t.Fatal(err)
			}
			lost, err := compat.Losses(saved, today)
			if err != nil {
				t.Fatal(err)
			}
			if len(lost) > 0 {
				t.Errorf("programs that read %s today would lose\n  %s\nMake a new form instead, and send both for a while", e.EventName(), strings.Join(lost, "\n  "))
			}
		})
	}
}
