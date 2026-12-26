package main

import "meridian/measure/internal/plant"

// A mistake is something that a person could do to the finished program in a hurry.
type mistake struct {
	about string // the part of the program that it's in
	what  string
	edits []plant.Edit
	then  []string // a command that such a person would run after the edit
	guess string   // the layers that we expected to notice it, written down before the first run
}

const (
	gen     = "internal/disputes/pgstore/db/queries.sql.go"
	queries = "internal/disputes/pgstore/queries.sql"
)

// These twelve, and the guesses, were written down on 24 December 2026, before any of
// them had run.
var mistakes = []mistake{
	{"rules", "evidence at the due moment still counts", []plant.Edit{
		{"internal/disputes/evidence.go", "if !now.Before(d.EvidenceDueAt) {", "if now.After(d.EvidenceDueAt) {"},
	}, nil, "rules web component"},
	{"rules", "a merchant can give up after sending evidence", []plant.Edit{
		{"internal/disputes/accept.go", "	case EvidenceSent:\n		return ErrAlreadySent\n", ""},
	}, nil, "rules web"},

	{"SQL", "GetDispute without the brackets around OR", []plant.Edit{
		{queries, "-- name: GetDispute :one\n-- The caller is part of the question. When both parts are left empty, no row fits.\nSELECT * FROM disputes\nWHERE id = @id AND (merchant_id = @merchant_id OR @staff::boolean);",
			"-- name: GetDispute :one\n-- The caller is part of the question. When both parts are left empty, no row fits.\nSELECT * FROM disputes\nWHERE id = @id AND merchant_id = @merchant_id OR @staff::boolean;"},
		{gen, "WHERE id = $1 AND (merchant_id = $2 OR $3::boolean)\n`", "WHERE id = $1 AND merchant_id = $2 OR $3::boolean\n`"},
	}, nil, "repository component"},
	{"SQL", "UpdateDispute doesn't count the version up", []plant.Edit{
		{queries, "    closed_at       = @closed_at,\n    version         = version + 1\n", "    closed_at       = @closed_at\n"},
		{gen, ",\n    version         = version + 1\n", "\n"},
	}, nil, "repository component"},

	{"mapping", "a row's opened_at is read as its due moment", []plant.Edit{
		{"internal/disputes/pgstore/pgstore.go", "EvidenceDueAt: r.EvidenceDueAt.UTC(),", "EvidenceDueAt: r.OpenedAt.UTC(),"},
	}, nil, "repository component"},
	{"mapping", "a conflict is answered with 503", []plant.Edit{
		{"internal/disputes/httpapi/refuse.go", "disputes.KindConflict:  http.StatusConflict,", "disputes.KindConflict:  http.StatusServiceUnavailable,"},
	}, nil, "web component"},

	{"wiring", "main reads DB_URL instead of DATABASE_URL", []plant.Edit{
		{"cmd/disputesd/main.go", `os.Getenv("DATABASE_URL")`, `os.Getenv("DB_URL")`},
	}, nil, "end-to-end"},
	{"wiring", "openDatabase sets no lock_timeout", []plant.Edit{
		{"cmd/disputesd/main.go", "	if cfg.ConnConfig.RuntimeParams[\"lock_timeout\"] == \"\" {\n		cfg.ConnConfig.RuntimeParams[\"lock_timeout\"] = \"3s\"\n	}\n", ""},
	}, nil, ""},

	{"contract", "the code too_late becomes evidence_too_late", []plant.Edit{
		{"internal/disputes/evidence.go", `Code: "too_late"`, `Code: "evidence_too_late"`},
	}, nil, "web component"},
	{"contract", "evidence_due_at is called due_at, everywhere", []plant.Edit{
		{"api/openapi.yaml", "        - evidence_due_at\n", "        - due_at\n"},
		{"api/openapi.yaml", "        evidence_due_at:\n", "        due_at:\n          x-go-name: EvidenceDueAt\n"},
	}, []string{"go", "generate", "./api"}, "web"},

	{"concurrency", "LockDispute without FOR UPDATE", []plant.Edit{
		{queries, "\nFOR UPDATE;", ";"},
		{gen, "\nFOR UPDATE\n`", "\n`"},
	}, nil, "repository"},
	{"concurrency", "the stop signal cuts running requests off", []plant.Edit{
		{"cmd/disputesd/main.go", "context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)", "context.WithTimeout(ctx, stopTimeout)"},
	}, nil, "component"},
}
