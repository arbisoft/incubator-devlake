WITH
-- include: bots
,
-- include: merged_prs
,
ev AS (
  SELECT
    m.id,
    m.merged_date,
    c.created_date AS at,
    LEAD(c.created_date) OVER (PARTITION BY m.id ORDER BY c.created_date, c.id) AS next_at
  FROM merged_prs m
  JOIN pull_request_comments c ON c.pull_request_id = m.id
  LEFT JOIN bots b ON b.id = c.account_id
  WHERE c.created_date < m.merged_date
    AND c.created_date < @to
    AND c.account_id <> m.author_id
    AND c.account_id NOT LIKE '%:0'
    AND b.id IS NULL
    AND ((c.type = 'REVIEW' AND c.status <> 'APPROVED') OR c.type IN ('DIFF', 'NORMAL'))
),
rounds AS (
  SELECT
    ev.id,
    1 + SUM(EXISTS (
      SELECT 1
      FROM pull_request_commits prc
      WHERE prc.pull_request_id = ev.id
        AND prc.commit_authored_date > ev.at
        AND prc.commit_authored_date <= COALESCE(ev.next_at, ev.merged_date)
    )) AS r
  FROM ev
  GROUP BY ev.id
)
SELECT
  CAST(AVG(r) AS DOUBLE) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM rounds
