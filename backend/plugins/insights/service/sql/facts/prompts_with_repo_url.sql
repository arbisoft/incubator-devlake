WITH
-- include: attributed_prompts
,
totals AS (
  SELECT COALESCE(SUM(u <> ''), 0) AS with_url, COUNT(*) AS prompts
  FROM attributed_prompts
)
SELECT
  CAST(with_url AS DOUBLE) / NULLIF(prompts, 0) AS value,
  CAST(prompts AS SIGNED) AS n,
  CAST(with_url AS DOUBLE) AS numerator,
  CAST(prompts AS DOUBLE) AS denominator
FROM totals
