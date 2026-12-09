WITH
-- include: bots
,
-- include: merged_prs
,
-- include: first_human_review
,
ranked AS (
  SELECT
    TIMESTAMPDIFF(MINUTE, m.created_date, f.first_at) / 60 AS hours,
    ROW_NUMBER() OVER (ORDER BY TIMESTAMPDIFF(MINUTE, m.created_date, f.first_at)) AS rn,
    COUNT(*) OVER () AS c
  FROM merged_prs m
  JOIN first_human_review f ON f.id = m.id
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.5) THEN hours END) AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM ranked
