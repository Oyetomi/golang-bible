# Chapter 28, Finding a Dispute: Search, Filters and Archives: claims

Checked on 2026-12-31. "Read" means the official page was fetched and read directly.
"Run" means our own program ran on an Apple M1, 8 cores, macOS 26.3.1, go1.27.4, PostgreSQL 17.6 (Homebrew), with other programs running.

## PostgreSQL documentation (read 2026-12-31)
| Claim | Source, read |
|---|---|
| `tsvector` stores preprocessed documents and `tsquery` represents processed queries; dictionaries eliminate stop words and normalize derived forms to lexemes using Snowball stemmer rules | postgresql.org/docs/current/textsearch-intro.html and textsearch-dictionaries.html |
| `websearch_to_tsquery` converts user input using web-search syntax and is more forgiving than `to_tsquery`; `ts_rank` ranks vectors by matching lexeme frequency and weights | postgresql.org/docs/current/textsearch-controls.html |
| `GENERATED ALWAYS AS (to_tsvector(...)) STORED` columns can be indexed directly with `USING GIN` | postgresql.org/docs/current/textsearch-tables.html and textsearch-indexes.html |
| `pg_trgm` provides GIN/GiST operator classes (`gin_trgm_ops`) and `word_similarity(text, text)` for fast trigram similarity searches | postgresql.org/docs/current/pgtrgm.html |
| GIN `fastupdate` buffers new entries in a pending list flushed into the main tree when it exceeds `gin_pending_list_limit` (default four megabytes / 4MB) or during `VACUUM` | postgresql.org/docs/current/gin.html and runtime-config-client.html |

## Measured by us (`modules/track-disputes/out/ch28/search.txt`)
Command: `sh modules/track-disputes/measure.sh 28` (`go run ./measure/searchbench`), 2026-12-31, load 12.22, PostgreSQL 17.6, 1,000,000 rows (250,000 live, 750,000 archived, 500 merchants):
- Seed time: 18.44 s; index build times: GIN FTS 16.86 s, GIN `pg_trgm` 12.63 s, 5 partial B-trees 1.72 s.
- Disk sizes: `search_disputes` 558 MB, `search_disputes_fts_idx` 198 MB, `search_disputes_trgm_idx` 105 MB, `search_disputes_all_live_opened_idx` 9,912 kB, `search_disputes_live_opened_idx` 12 MB.
- Word search (7 runs, 20 hits): `ILIKE '%coffee machine%'` all 1M median 179.71 ms (168.88–208.32 ms); `ILIKE` 250k live median 75.38 ms (64.67–83.98 ms); GIN FTS staff median 0.38 ms (0.35–0.80 ms); GIN FTS M-4 median 0.36 ms (0.33–0.72 ms); GIN `pg_trgm` typo `'cofee mashine'` median 33.46 ms (29.82–35.46 ms).
- Pagination (7 runs, 20/page): Page 1 OFFSET 0 median 0.11 ms (0.10–0.14 ms) vs keyset cursor 0.15 ms (0.13–0.19 ms); Page 5,000 OFFSET 99,980 median 15.77 ms (14.99–22.11 ms) vs keyset cursor 0.21 ms (0.14–0.30 ms).
- Live paging drift (10 pages × 20 rows, 3 changes/page): live inserts at top -> OFFSET 27 duplicates, keyset 0; live archives above -> OFFSET 24 skipped, keyset 0.
