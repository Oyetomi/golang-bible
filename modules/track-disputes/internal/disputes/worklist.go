package disputes

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"meridian/internal/money"
)

const (
	// SortByDue orders disputes by evidence deadline ascending (most urgent first), then ID.
	SortByDue = "due"
	// SortByOpened orders disputes by opened time descending (newest first), then ID.
	SortByOpened = "opened"

	DefaultWorklistLimit = 50
	MaxWorklistLimit     = 200
)

// WorklistItem is one row of the disputes worklist read model. It carries only the
// fields a list screen needs — never evidence text blobs or full credit histories.
type WorklistItem struct {
	ID               ID
	MerchantID       MerchantID
	PaymentID        PaymentID
	Amount           money.Money
	Reason           string
	Status           Status
	OpenedAt         time.Time
	EvidenceDueAt    time.Time
	Round            int
	EarlyCreditCount int
	EarlyCreditMinor int64
	Version          int64
}

// GetWorklistQuery asks for one page of the disputes worklist.
type GetWorklistQuery struct {
	Caller     Caller
	MerchantID MerchantID // staff filter only; merchants always see only Caller.MerchantID
	Status     string     // "", "open", "all", or one status name
	Sort       string     // "", "due", or "opened"
	Limit      int        // 0 means DefaultWorklistLimit (50); valid range 1..MaxWorklistLimit (200)
	Cursor     string     // opaque keyset token from the previous page's NextCursor
}

// WorklistPage is one keyset-paginated slice of the worklist.
type WorklistPage struct {
	Items      []WorklistItem
	NextCursor string
}

// WorklistReader reads the worklist directly from storage without loading aggregates.
type WorklistReader interface {
	ListWorklist(ctx context.Context, q GetWorklistQuery) (WorklistPage, error)
}

// WorklistCursor is the decoded keyset position of the last item on the previous page.
type WorklistCursor struct {
	Sort string    `json:"s"`
	At   time.Time `json:"t"`
	ID   ID        `json:"id"`
}

// NormalizedWorklist holds validated, caller-scoped worklist parameters for a reader.
type NormalizedWorklist struct {
	AllowAllMerchants bool
	MerchantID        MerchantID
	Status            string // "open", "all", or one exact status
	Sort              string // SortByDue or SortByOpened
	Limit             int
	Cursor            *WorklistCursor
	Empty             bool // true when Caller may see nothing
}

// NormalizeWorklist validates q and enforces caller visibility rules.
func NormalizeWorklist(q GetWorklistQuery) (NormalizedWorklist, error) {
	var fields []FieldError
	status := strings.TrimSpace(q.Status)
	if status == "" {
		status = "open"
	}
	if status != "open" && status != "all" {
		if _, ok := statusNamed(status); !ok {
			fields = append(fields, FieldError{Field: "status", Message: "must be open, all, or a known dispute status"})
		}
	}

	sortBy := strings.TrimSpace(q.Sort)
	if sortBy == "" {
		sortBy = SortByDue
	}
	if sortBy != SortByDue && sortBy != SortByOpened {
		fields = append(fields, FieldError{Field: "sort", Message: "must be due or opened"})
	}

	limit := q.Limit
	if limit == 0 {
		limit = DefaultWorklistLimit
	} else if limit < 0 || limit > MaxWorklistLimit {
		fields = append(fields, FieldError{Field: "limit", Message: "must be between 1 and 200"})
	}

	var cur *WorklistCursor
	if q.Cursor != "" {
		decoded, err := DecodeCursor(q.Cursor)
		if err != nil || decoded.Sort != sortBy || decoded.ID == "" || decoded.At.IsZero() {
			fields = append(fields, FieldError{Field: "cursor", Message: "is not a valid cursor for this sort order"})
		} else {
			cur = &decoded
		}
	}

	if len(fields) > 0 {
		return NormalizedWorklist{}, invalid(fields...)
	}

	// Empty caller sees nothing.
	if !q.Caller.Staff && !q.Caller.Network && q.Caller.MerchantID == "" {
		return NormalizedWorklist{Empty: true}, nil
	}

	out := NormalizedWorklist{
		Status: status,
		Sort:   sortBy,
		Limit:  limit,
		Cursor: cur,
	}
	if q.Caller.Staff || q.Caller.Network {
		if q.MerchantID != "" {
			out.MerchantID = q.MerchantID
		} else {
			out.AllowAllMerchants = true
		}
	} else {
		// Merchants always see only their own disputes, ignoring any MerchantID query filter.
		out.MerchantID = q.Caller.MerchantID
	}
	return out, nil
}

// EncodeCursor turns the last item's sort key and ID into an opaque keyset token.
func EncodeCursor(sortBy string, at time.Time, id ID) string {
	raw, _ := json.Marshal(WorklistCursor{Sort: sortBy, At: at.UTC(), ID: id})
	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeCursor parses a cursor produced by EncodeCursor.
func DecodeCursor(token string) (WorklistCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return WorklistCursor{}, err
	}
	var c WorklistCursor
	if err := json.Unmarshal(raw, &c); err != nil {
		return WorklistCursor{}, err
	}
	c.At = c.At.UTC()
	return c, nil
}

// ParseStatus turns a stored status name into a Status value for read models inside this module.
func ParseStatus(name string) (Status, bool) {
	return statusNamed(name)
}
