package search

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
	if !c.OpenedAt.IsZero() {
		c.OpenedAt = whole(c.OpenedAt)
	}
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeCursor parses a cursor string and checks that it belongs to wantSort.
func DecodeCursor(raw string, wantSort Sort) (Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return Cursor{}, fmt.Errorf("%w: %v", ErrBadCursor, err)
	}
	var c Cursor
	if err := json.Unmarshal(b, &c); err != nil {
		return Cursor{}, fmt.Errorf("%w: %v", ErrBadCursor, err)
	}
	if c.Sort != wantSort || c.ID == "" {
		return Cursor{}, ErrBadCursor
	}
	switch wantSort {
	case SortNewest, SortOldest:
		if c.OpenedAt.IsZero() {
			return Cursor{}, ErrBadCursor
		}
		c.OpenedAt = whole(c.OpenedAt)
	case SortAmountDesc, SortAmountAsc:
		if c.Amount <= 0 {
			return Cursor{}, ErrBadCursor
		}
	default:
		return Cursor{}, ErrBadSort
	}
	return c, nil
}

type sortSpec struct {
	orderBy string
	byDate  bool
	op      string // "<" for DESC, ">" for ASC
}

// allowSort maps a caller's Sort to hardcoded SQL fragments. No caller string
// ever enters the query text.
func allowSort(s Sort) (Sort, sortSpec, error) {
	if s == "" {
		s = SortNewest
	}
	switch s {
	case SortNewest:
		return s, sortSpec{orderBy: `opened_at DESC, id COLLATE "C" DESC`, byDate: true, op: "<"}, nil
	case SortOldest:
		return s, sortSpec{orderBy: `opened_at ASC, id COLLATE "C" ASC`, byDate: true, op: ">"}, nil
	case SortAmountDesc:
		return s, sortSpec{orderBy: `amount_minor DESC, id COLLATE "C" DESC`, byDate: false, op: "<"}, nil
	case SortAmountAsc:
		return s, sortSpec{orderBy: `amount_minor ASC, id COLLATE "C" ASC`, byDate: false, op: ">"}, nil
	default:
		return "", sortSpec{}, fmt.Errorf("%w: %q", ErrBadSort, s)
	}
}

func cursorFor(s Sort, d Document) string {
	c := Cursor{Sort: s, ID: d.ID}
	switch s {
	case SortNewest, SortOldest:
		c.OpenedAt = whole(d.OpenedAt)
	case SortAmountDesc, SortAmountAsc:
		c.Amount = d.AmountMinor
	}
	return EncodeCursor(c)
}

// Find returns one filtered, sorted page of disputes for caller using keyset pagination.
// Live queries read search_disputes_live via tableFor so archived rows stay hidden by default.
func (s *Store) Find(ctx context.Context, caller Caller, q Query) (Page, error) {
	sortKey, spec, err := allowSort(q.Sort)
	if err != nil {
		return Page{}, err
	}
	if !q.From.IsZero() && !q.To.IsZero() && q.From.After(q.To) {
		return Page{}, fmt.Errorf("%w: from is after to", ErrBadRange)
	}
	if q.MinAmount < 0 || q.MaxAmount < 0 || (q.MaxAmount > 0 && q.MinAmount > q.MaxAmount) {
		return Page{}, fmt.Errorf("%w: invalid amount bounds", ErrBadRange)
	}
	var cur Cursor
	hasCur := q.Cursor != ""
	if hasCur {
		cur, err = DecodeCursor(q.Cursor, sortKey)
		if err != nil {
			return Page{}, err
		}
	}
	if !caller.valid() {
		return Page{Items: []Document{}}, nil
	}

	args := []any{caller.MerchantID, caller.Staff}
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	where := []string{`(merchant_id = $1 OR $2::boolean)`}
	if status := strings.TrimSpace(q.Status); status != "" {
		where = append(where, `status = `+addArg(status))
	}
	if !q.From.IsZero() {
		where = append(where, `opened_at >= `+addArg(whole(q.From)))
	}
	if !q.To.IsZero() {
		where = append(where, `opened_at < `+addArg(whole(q.To)))
	}
	if q.MinAmount > 0 {
		where = append(where, `amount_minor >= `+addArg(q.MinAmount))
	}
	if q.MaxAmount > 0 {
		where = append(where, `amount_minor <= `+addArg(q.MaxAmount))
	}
	if text := strings.TrimSpace(q.Text); text != "" {
		p := addArg(text)
		where = append(where, `search_vec @@ (websearch_to_tsquery('english', `+p+`) || websearch_to_tsquery('simple', `+p+`))`)
	}
	if hasCur {
		if spec.byDate {
			p1, p2 := addArg(cur.OpenedAt), addArg(cur.ID)
			where = append(where, fmt.Sprintf(`(opened_at, id COLLATE "C") %s (%s, %s)`, spec.op, p1, p2))
		} else {
			p1, p2 := addArg(cur.Amount), addArg(cur.ID)
			where = append(where, fmt.Sprintf(`(amount_minor, id COLLATE "C") %s (%s, %s)`, spec.op, p1, p2))
		}
	}

	limit := clampLimit(q.Limit)
	limArg := addArg(limit + 1)

	sql := `SELECT ` + docColumns + ` FROM ` + tableFor(q.IncludeArchived) + ` WHERE ` +
		strings.Join(where, " AND ") +
		` ORDER BY ` + spec.orderBy + ` LIMIT ` + limArg

	rows, err := s.pool.Query(ctx, sql, args...)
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
		next = cursorFor(sortKey, items[len(items)-1])
	}
	return Page{Items: items, NextCursor: next}, nil
}
