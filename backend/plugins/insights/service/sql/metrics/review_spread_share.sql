WITH
-- include: bots
,
per_reviewer AS (
  SELECT c.account_id, COUNT(*) AS reviews
  FROM project_mapping pm
  JOIN pull_requests p ON p.base_repo_id = pm.row_id
  JOIN pull_request_comments c ON c.pull_request_id = p.id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND c.type = 'REVIEW'
    AND c.account_id <> p.author_id
    AND c.created_date >= @from
    AND c.created_date < @to
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
  GROUP BY c.account_id
),
running AS (
  SELECT
    reviews,
    SUM(reviews) OVER (ORDER BY reviews DESC ROWS UNBOUNDED PRECEDING) AS cumulative,
    SUM(reviews) OVER () AS total,
    COUNT(*) OVER () AS reviewers
  FROM per_reviewer
)
SELECT
  CAST(SUM(cumulative - reviews < total / 2) AS DOUBLE) / NULLIF(MAX(reviewers), 0) AS value,
  CAST(COALESCE(MAX(total), 0) AS SIGNED) AS n,
  CAST(COALESCE(SUM(cumulative - reviews < total / 2), 0) AS DOUBLE) AS numerator,
  CAST(COALESCE(MAX(reviewers), 0) AS DOUBLE) AS denominator
FROM running
