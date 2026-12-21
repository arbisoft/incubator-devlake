WITH
-- include: bots
,
-- include: merged_prs
,
-- include: ai_prs
,
-- include: first_review
,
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
    AND COALESCE(prc.commit_author_email, '') NOT REGEXP '^(project|group)_[0-9]+_bot'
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
