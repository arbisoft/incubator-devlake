WITH
-- include: bots
,
-- include: merged_prs
,
first_review AS (
  SELECT m.id, MIN(c.created_date) AS first_at
  FROM merged_prs m
  JOIN pull_request_comments c ON c.pull_request_id = m.id
  WHERE c.type = 'REVIEW'
    AND c.created_date < @to
    AND c.account_id <> m.author_id
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
  GROUP BY m.id
)
SELECT
  CAST(COALESCE(SUM(prc.commit_authored_date > f.first_at), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(prc.commit_authored_date > f.first_at), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM first_review f
JOIN pull_request_commits prc ON prc.pull_request_id = f.id
WHERE COALESCE(prc.commit_author_name, '') NOT LIKE '%[bot]%'
  AND COALESCE(prc.commit_author_email, '') NOT LIKE '%[bot]%'
