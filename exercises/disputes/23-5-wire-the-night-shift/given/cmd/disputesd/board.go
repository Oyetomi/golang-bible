package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"meridian/internal/board"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

// boardEdition is the edition of the board that this program makes. Count it up when old
// events should be read in a new way: after a mistake in boardRoutes, or for a new column.
// The program then makes the new edition beside the old one, and switches when it's ready.
const boardEdition = 1

// A staffBoard is the board, and what this program does for it.
type staffBoard struct {
	*board.Board
	mine int // the edition that this program makes
	done func(ctx context.Context, edition int) (uint64, error)
	now  func() time.Time
	log  *slog.Logger

	// fill tells a new edition what the broker has forgotten. nil when there's no archive.
	fill func(ctx context.Context, edition int) error
	// notice sets X-Board-Lag-Seconds and X-Board-Notice on GET /board responses.
	notice func(ctx context.Context, w http.ResponseWriter) string
}

// listen follows the news for the edition that everybody sees, and for the one that this
// program makes. Mostly, they are the same.
func (s *staffBoard) listen(ctx context.Context, router *messaging.Router) error {
	shown, err := s.Shown(ctx)
	if err != nil {
		return err
	}
	if shown > s.mine {
		// A newer copy of this program has already switched. This one only reads.
		s.log.Info("the board comes from a newer program", "edition", shown, "ours", s.mine)
		return nil
	}
	for _, edition := range slices.Compact([]int{shown, s.mine}) {
		if edition != 0 {
			expired := messaging.On(func(ctx context.Context, e contracts.DisputeExpired) error {
				return s.StatusChanged(ctx, edition, board.Status{
					Dispute: e.DisputeID, Name: "expired", At: messaging.MessageTime(ctx), Version: e.Version,
				})
			})
			router.Listen(board.Listener(edition), append(boardRoutes(s.Board, edition), expired)...)
		}
	}
	return nil
}

// change switches to this program's edition as soon as it's ready. It returns when that's
// done, or when ctx ends.
func (s *staffBoard) change(ctx context.Context, every time.Duration) {
	look := time.NewTicker(every)
	defer look.Stop()
	filled := s.fill == nil
	for {
		shown, err := s.Shown(ctx)
		if err == nil && shown >= s.mine {
			return
		}
		if err == nil && !filled {
			err = s.fill(ctx, s.mine)
			filled = err == nil
		}
		if err == nil {
			err = s.Switch(ctx, s.mine, s.done)
		}
		switch {
		case err == nil:
			s.log.Info("the board has a new edition", "edition", s.mine, "before", shown)
			return
		case ctx.Err() != nil:
			return
		case !errors.Is(err, board.ErrNotReady):
			s.log.Warn("the board stays as it is for now", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-look.C:
		}
	}
}

// ServeHTTP answers GET /board. JSON callers keep getting []board.Row plus
// X-Board-Lag-Seconds and X-Board-Notice headers; plain-text callers (format=text or
// Accept: text/plain) get the warning banner printed as the very first line.
func (s *staffBoard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var notice string
	if s.notice != nil {
		notice = s.notice(r.Context(), w)
	}
	rows, err := s.List(r.Context(), s.now(), 200)
	if err != nil {
		s.log.Error("the board can't be read", "err", err)
		http.Error(w, "the board can't be read right now", http.StatusInternalServerError)
		return
	}
	if r.URL.Query().Has("needs") {
		rows = slices.DeleteFunc(rows, func(r board.Row) bool { return r.Needs == "" })
	}
	if r.URL.Query().Get("format") == "text" || strings.Contains(r.Header.Get("Accept"), "text/plain") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, formatBoardText(notice, rows))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rows) // this can only fail when the client is gone
}
