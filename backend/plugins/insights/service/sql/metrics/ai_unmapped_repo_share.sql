WITH
-- include: attributed_prompts
,
totals AS (
  SELECT COALESCE(SUM(ku IS NULL), 0) AS unmapped, COUNT(*) AS prompts
  FROM attributed_prompts
)
SELECT
  CAST(unmapped AS DOUBLE) / NULLIF(prompts, 0) AS value,
  CAST(prompts AS SIGNED) AS n,
  CAST(unmapped AS DOUBLE) AS numerator,
  CAST(prompts AS DOUBLE) AS denominator
FROM totals
