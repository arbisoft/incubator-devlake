WITH
-- include: attributed_prompts
,
totals AS (
  SELECT
    SUM(cr) AS cache_read,
    SUM(i + cr + cc) AS all_input,
    COUNT(DISTINCT session_id) AS sessions
  FROM attributed_prompts
)
SELECT
  CAST(cache_read AS DOUBLE) / NULLIF(all_input, 0) AS value,
  CAST(sessions AS SIGNED) AS n,
  CAST(COALESCE(cache_read, 0) AS DOUBLE) AS numerator,
  CAST(COALESCE(all_input, 0) AS DOUBLE) AS denominator
FROM totals
