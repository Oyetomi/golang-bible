package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/measure/made"
)

// question asks PostgreSQL what we won last spring, and leaves the answer and the time
// in a file for the program that asks the archive.
func question(ctx context.Context, pool *pgxpool.Pool) {
	from, to := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)
	var said string
	times, err := made.Take(5, func() error {
		said = ""
		rows, err := pool.Query(ctx, Spring, from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var reason string
			var n int
			if err := rows.Scan(&reason, &n); err != nil {
				return err
			}
			said += fmt.Sprintf("%s %d\n", reason, n)
		}
		return rows.Err()
	})
	made.Check(err)
	made.Check(os.WriteFile(os.Getenv("ARCHIVE")+".postgres", []byte(times.String()+"\n"+said), 0o600))
}

// Spring is the question in SQL. $1 is the first moment of spring, and $2 the first one
// after it.
const Spring = `
SELECT o.data->>'reason' AS reason, count(*)
FROM (
    SELECT DISTINCT ON (data->>'dispute_id') data->>'dispute_id' AS id, subject
    FROM events
    WHERE ((subject = 'event.disputes.dispute_decided' AND (data->>'won')::bool) OR subject = 'event.disputes.second_round_opened')
      AND time >= $1 AND time < $2
    ORDER BY data->>'dispute_id', time DESC
) AS last
JOIN events o ON o.data->>'dispute_id' = last.id
             AND o.subject = 'event.disputes.dispute_opened'
             AND o.time >= $1 - interval '120 days' AND o.time < $2
WHERE last.subject = 'event.disputes.dispute_decided'
GROUP BY reason ORDER BY reason`
