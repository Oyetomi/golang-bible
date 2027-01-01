package search

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// Sort chooses how Find orders disputes. Only these fixed values are accepted.
type Sort string

const (
	SortNewest     Sort = "opened_desc"
	SortOldest     Sort = "opened_asc"
	SortAmountDesc Sort = "amount_desc"
	SortAmountAsc  Sort = "amount_asc"
)

var (
	ErrBadSort   = errors.New("unknown sort order")
	ErrBadCursor = errors.New("invalid page cursor")
	ErrBadRange  = errors.New("invalid filter range")
)

// Query describes one filtered, sorted page of disputes.
type Query struct {
	Text            string
	Status          string
	From            time.Time // inclusive when non-zero
	To              time.Time // exclusive when non-zero
	MinAmount       int64     // inclusive when > 0
	MaxAmount       int64     // inclusive when > 0
	Sort            Sort
	Limit           int
	Cursor          string
	IncludeArchived bool
}

// Page is one slice of matching disputes and a token for the next page.
type Page struct {
	Items      []Document
	NextCursor string
}

// Cursor points to the last dispute on a page so the next page resumes right after it.
type Cursor struct {
	Sort     Sort      `json:"s"`
	OpenedAt time.Time `json:"o,omitzero"`
	Amount   int64     `json:"a,omitempty"`
	ID       string    `json:"i"`
}

// EncodeCursor turns a cursor into an opaque URL-safe string.
func EncodeCursor(c Cursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeCursor parses a cursor string and checks that it belongs to wantSort.
func DecodeCursor(raw string, wantSort Sort) (Cursor, error) {
	// TODO: decode base64url JSON and validate sort, ID, and sort-key fields.
	return Cursor{Sort: wantSort}, nil
}

// Find returns one filtered, sorted page of disputes for caller.
func (s *Store) Find(ctx context.Context, caller Caller, q Query) (Page, error) {
	// TODO: validate Sort against a closed allowlist, validate ranges and Cursor,
	// enforce caller scope and filters, and replace OFFSET with keyset pagination.
	offset, _ := strconv.Atoi(q.Cursor)
	limit := clampLimit(q.Limit)
	rows, err := s.pool.Query(ctx, `
		SELECT `+docColumns+`
		FROM search_disputes
		WHERE (merchant_id = $1 OR $2::boolean)
		ORDER BY opened_at DESC, id COLLATE "C" DESC
		LIMIT $3 OFFSET $4`, caller.MerchantID, caller.Staff, limit+1, offset)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := []Document{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return Page{}, err
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	var next string
	if len(items) > limit {
		items = items[:limit]
		next = strconv.Itoa(offset + limit)
	}
	return Page{Items: items, NextCursor: next}, nil
}
