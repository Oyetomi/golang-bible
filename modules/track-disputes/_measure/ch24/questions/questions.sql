-- Each question starts with "-- ?". The program prints the question, the SQL and
-- the answer.
-- ? 1. How did D-17 come to be lost? The row says:
SELECT status, CASE WHEN second_opened_at IS NULL THEN 1 ELSE 2 END AS round, closed_at
FROM disputes WHERE id = 'D-17';
-- ? 1. How did D-17 come to be lost? The events say:
SELECT version, at, who, name
FROM dispute_events WHERE dispute_id = 'D-17' ORDER BY version;
-- ? 2. How many disputes were waiting for a merchant when June 2027 ended?
SELECT count(*) AS waiting FROM (
    SELECT DISTINCT ON (dispute_id) name
    FROM dispute_events
    WHERE at < '2027-07-01 00:00:00+00' AND name <> 'early_credit_given'
    ORDER BY dispute_id, version DESC
) AS last
WHERE name IN ('dispute_opened', 'second_round_opened');
-- ? 3. Do merchants who answer on the last day lose more often?
SELECT CASE WHEN sent.at < opened.at + interval '6 days'
            THEN 'earlier' ELSE 'on the last day' END AS answered,
       count(*) AS disputes,
       round(100.0 * avg((ended.name = 'dispute_lost')::int), 1) AS lost_percent
FROM dispute_events AS opened
JOIN LATERAL (
    SELECT version, at FROM dispute_events
    WHERE dispute_id = opened.dispute_id AND name = 'evidence_sent'
    ORDER BY version LIMIT 1
) AS sent ON true
JOIN dispute_events AS ended
  ON ended.dispute_id = opened.dispute_id AND ended.version = sent.version + 1
WHERE opened.version = 1
GROUP BY answered ORDER BY answered;
