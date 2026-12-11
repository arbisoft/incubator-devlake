WITH
-- include: merged_prs
,
-- include: attributed_prompts
,
spend AS (
  SELECT SUM(cost) AS cost FROM attributed_prompts
)
SELECT
  CAST((SELECT cost FROM spend) AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM merged_prs), 0) AS value,
  CAST((SELECT COUNT(*) FROM merged_prs) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
