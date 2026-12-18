WITH
-- include: bots
,
-- include: merged_prs
,
-- include: ai_prs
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
),
per_pr AS (
  SELECT
    f.id,
    a.id IS NOT NULL AS is_ai,
    COUNT(*) AS commits,
    SUM(prc.commit_authored_date > f.first_at) AS after_review
  FROM first_review f
  JOIN pull_request_commits prc ON prc.pull_request_id = f.id
  LEFT JOIN ai_prs a ON a.id = f.id
  WHERE COALESCE(prc.commit_author_name, '') NOT LIKE '%[bot]%'
    AND COALESCE(prc.commit_author_email, '') NOT LIKE '%[bot]%'
  GROUP BY f.id, a.id IS NOT NULL
),
sides AS (
  SELECT
    COALESCE(SUM(CASE WHEN is_ai = 1 THEN 1 END), 0) AS ai_prs_n,
    COALESCE(SUM(CASE WHEN is_ai = 0 THEN 1 END), 0) AS other_prs_n,
    SUM(CASE WHEN is_ai = 1 THEN commits END) AS ai_commits,
    SUM(CASE WHEN is_ai = 1 THEN after_review END) AS ai_after,
    SUM(CASE WHEN is_ai = 0 THEN commits END) AS other_commits,
    SUM(CASE WHEN is_ai = 0 THEN after_review END) AS other_after
  FROM per_pr
)
SELECT
  (ai_after / NULLIF(ai_commits, 0)) / NULLIF(other_after / NULLIF(other_commits, 0), 0) AS value,
  CAST(LEAST(ai_prs_n, other_prs_n) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM sides
