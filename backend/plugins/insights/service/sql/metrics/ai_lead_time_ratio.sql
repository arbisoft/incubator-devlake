WITH
-- include: merged_prs
,
-- include: ai_prs
,
durations AS (
  SELECT
    a.id IS NOT NULL AS is_ai,
    TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, p.merged_date) / 60 AS h
  FROM merged_prs p
  JOIN project_pr_metrics m ON m.id = p.id AND m.project_name IN (@projects)
  LEFT JOIN ai_prs a ON a.id = p.id
  WHERE m.first_commit_authored_date IS NOT NULL
    AND TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, p.merged_date) >= 0
),
ranked AS (
  SELECT
    is_ai, h,
    ROW_NUMBER() OVER (PARTITION BY is_ai ORDER BY h) AS rn,
    COUNT(*) OVER (PARTITION BY is_ai) AS c
  FROM durations
),
sides AS (
  SELECT
    MAX(CASE WHEN is_ai = 1 AND rn = CEIL(c * 0.5) THEN h END) AS ai_p50,
    MAX(CASE WHEN is_ai = 0 AND rn = CEIL(c * 0.5) THEN h END) AS other_p50,
    COALESCE(MAX(CASE WHEN is_ai = 1 THEN c END), 0) AS ai_n,
    COALESCE(MAX(CASE WHEN is_ai = 0 THEN c END), 0) AS other_n
  FROM ranked
)
SELECT
  ai_p50 / NULLIF(other_p50, 0) AS value,
  CAST(LEAST(ai_n, other_n) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM sides
