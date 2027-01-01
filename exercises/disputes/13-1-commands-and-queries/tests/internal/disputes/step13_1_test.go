package disputes_test

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
)

func TestAppCommandsAndQueries(t *testing.T) {
	now := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	var logBuf bytes.Buffer
	var ops []string

	svc := disputes.NewService(memstore.New(), func() time.Time { return now })
	app := disputes.NewApp(svc, disputes.AppOptions{
		Log: slog.New(slog.NewTextHandler(&logBuf, nil)),
		Observe: func(name string, _ time.Duration, _ error) {
			ops = append(ops, name)
		},
	})

	staff := disputes.Caller{Staff: true}
	acme := disputes.Caller{MerchantID: "M-4"}

	d, err := app.Open.Handle(t.Context(), disputes.OpenDisputeCmd{
		Caller: staff,
		Details: disputes.Details{
			MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received",
		},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	const secretEvidence = "courier record signed by buyer at 14 Harbour Street"
	d, err = app.SendEvidence.Handle(t.Context(), disputes.SendEvidenceCmd{
		Caller: acme, ID: d.ID(), Text: secretEvidence,
	})
	if err != nil || d.Status() != disputes.EvidenceSent {
		t.Fatalf("SendEvidence = (%q, %v); want evidence_sent", d.Status(), err)
	}
	got, err := app.Get.Handle(t.Context(), disputes.GetDisputeQuery{Caller: acme, ID: d.ID()})
	if err != nil || got.ID() != d.ID() || got.Version() != 2 {
		t.Fatalf("Get = (%s, v%d, %v); want (%s, v2, nil)", got.ID(), got.Version(), err, d.ID())
	}

	wantOps := []string{"disputes.open", "disputes.send_evidence", "disputes.get"}
	if !slices.Equal(ops, wantOps) {
		t.Errorf("observed ops = %v; want %v", ops, wantOps)
	}
	if strings.Contains(logBuf.String(), secretEvidence) {
		t.Errorf("App logging leaked evidence text into logs:\n%s", logBuf.String())
	}
}
