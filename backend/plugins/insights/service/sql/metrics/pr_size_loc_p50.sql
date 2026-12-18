WITH
-- include: merged_prs
,
ranked AS (
  SELECT loc, ROW_NUMBER() OVER (ORDER BY loc) AS rn, COUNT(*) OVER () AS c
  FROM merged_prs
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.5) THEN loc END) AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM ranked
