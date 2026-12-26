// Package common has what everybody needs.
package common

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/money"
	"meridian/internal/notify"
)

// Connect connects to our database.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) { return pgxpool.New(ctx, url) }

// WriteJSON answers a request.
func WriteJSON(w http.ResponseWriter, v any) error { return json.NewEncoder(w).Encode(v) }

// Half is for early credits.
func Half(m money.Money) (money.Money, error) { return money.New(m.Minor()/2, m.Currency()) }

// Mail sends a letter.
func Mail(ctx context.Context, s notify.Sender, l notify.Letter) error { return s.Send(ctx, l) }
