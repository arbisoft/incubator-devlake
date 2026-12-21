WITH
-- include: bots
,
-- include: merged_prs
,
reviewed AS (
  SELECT DISTINCT m.id
  FROM merged_prs m
  JOIN pull_request_comments c ON c.pull_request_id = m.id
  WHERE c.type = 'REVIEW'
    AND c.created_date < m.merged_date
    AND c.account_id <> m.author_id
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
)
SELECT
  CAST(COALESCE(SUM(r.id IS NULL), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(r.id IS NULL), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM merged_prs m
LEFT JOIN reviewed r ON r.id = m.id
WHERE m.author_id NOT IN (SELECT id FROM bots)
