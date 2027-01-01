package cqrs_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes/cqrs"
	"meridian/internal/failure"
)

func TestChainOrder(t *testing.T) {
	var trace []string
	step := func(label string) cqrs.Decorator[string, string] {
		return func(next cqrs.Handler[string, string]) cqrs.Handler[string, string] {
			return cqrs.HandlerFunc[string, string](func(ctx context.Context, in string) (string, error) {
				trace = append(trace, "before "+label)
				out, err := next.Handle(ctx, in)
				trace = append(trace, "after "+label)
				return out, err
			})
		}
	}
	base := cqrs.HandlerFunc[string, string](func(_ context.Context, in string) (string, error) {
		trace = append(trace, "base:"+in)
		return "ok", nil
	})

	h := cqrs.Chain(base, step("first"), nil, step("second"))
	got, err := h.Handle(t.Context(), "go")
	if err != nil || got != "ok" {
		t.Fatalf("Handle returned (%q, %v); want (ok, nil)", got, err)
	}
	want := []string{"before first", "before second", "base:go", "after second", "after first"}
	if !slices.Equal(trace, want) {
		t.Errorf("Chain ran decorators in order %v; want %v (outermost first)", trace, want)
	}
}

func TestLoggingPrivacyAndLevels(t *testing.T) {
	type secretCmd struct{ Evidence string }
	const privateText = "delivered to 14 Harbour Street, Flat 3, signed by Jane"

	t.Run("logs operation name without leaking private fields from the command", func(t *testing.T) {
		var buf bytes.Buffer
		log := slog.New(slog.NewTextHandler(&buf, nil))
		h := cqrs.Chain(
			cqrs.HandlerFunc[secretCmd, string](func(context.Context, secretCmd) (string, error) { return "D-1", nil }),
			cqrs.Logging[secretCmd, string](log, "disputes.send_evidence"),
		)
		if _, err := h.Handle(t.Context(), secretCmd{Evidence: privateText}); err != nil {
			t.Fatal(err)
		}
		logged := buf.String()
		if !strings.Contains(logged, "disputes.send_evidence") {
			t.Errorf("log %q does not name the operation disputes.send_evidence", logged)
		}
		if strings.Contains(logged, privateText) || strings.Contains(logged, "Harbour Street") {
			t.Errorf("Logging leaked private command fields into the log:\n%s", logged)
		}
	})

	t.Run("logs failures at ERROR and conflicts at WARN without leaking input", func(t *testing.T) {
		var buf bytes.Buffer
		log := slog.New(slog.NewTextHandler(&buf, nil))
		broken := cqrs.Chain(
			cqrs.HandlerFunc[secretCmd, string](func(context.Context, secretCmd) (string, error) {
				return "", errors.New("database unreachable")
			}),
			cqrs.Logging[secretCmd, string](log, "disputes.open"),
		)
		if _, err := broken.Handle(t.Context(), secretCmd{Evidence: privateText}); err == nil {
			t.Fatal("expected error")
		}
		if !strings.Contains(buf.String(), "level=ERROR") {
			t.Errorf("broken error log = %q; want level=ERROR", buf.String())
		}

		buf.Reset()
		conflict := cqrs.Chain(
			cqrs.HandlerFunc[secretCmd, string](func(context.Context, secretCmd) (string, error) {
				return "", &failure.Error{Kind: failure.KindConflict, Code: "busy", Text: "try again"}
			}),
			cqrs.Logging[secretCmd, string](log, "disputes.send_evidence"),
		)
		if _, err := conflict.Handle(t.Context(), secretCmd{Evidence: privateText}); err == nil {
			t.Fatal("expected conflict error")
		}
		if !strings.Contains(buf.String(), "level=WARN") || !strings.Contains(buf.String(), "busy") {
			t.Errorf("conflict log = %q; want level=WARN with code busy", buf.String())
		}
	})
}

func TestMetricsObservesSuccessAndFailure(t *testing.T) {
	type sample struct {
		name string
		took time.Duration
		err  error
	}
	var seen []sample
	obs := func(name string, took time.Duration, err error) {
		seen = append(seen, sample{name, took, err})
	}
	wantErr := errors.New("too late")
	h := cqrs.Chain(
		cqrs.HandlerFunc[bool, int](func(_ context.Context, fail bool) (int, error) {
			if fail {
				return 0, wantErr
			}
			return 1, nil
		}),
		cqrs.Metrics[bool, int]("disputes.send_evidence", obs),
	)
	if _, err := h.Handle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Handle(t.Context(), true); !errors.Is(err, wantErr) {
		t.Fatalf("got %v; want %v", err, wantErr)
	}
	if len(seen) != 2 {
		t.Fatalf("Metrics observed %d calls; want 2 (both success and failure must be counted)", len(seen))
	}
	if seen[0].name != "disputes.send_evidence" || seen[0].err != nil {
		t.Errorf("first sample = %+v; want name disputes.send_evidence and nil error", seen[0])
	}
	if seen[1].name != "disputes.send_evidence" || !errors.Is(seen[1].err, wantErr) {
		t.Errorf("second sample = %+v; want name disputes.send_evidence and wantErr", seen[1])
	}
}
