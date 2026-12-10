WITH
-- include: bots
,
-- include: merged_prs
,
rounds AS (
  SELECT m.id, 1 + COUNT(c.id) AS r
  FROM merged_prs m
  LEFT JOIN pull_request_comments c
    ON c.pull_request_id = m.id
    AND c.created_date < @to
    AND c.type = 'REVIEW'
    AND c.status = 'CHANGES_REQUESTED'
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
  GROUP BY m.id
),
ranked AS (
  SELECT r, ROW_NUMBER() OVER (ORDER BY r) AS rn, COUNT(*) OVER () AS c
  FROM rounds
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.5) THEN r END) AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM ranked
