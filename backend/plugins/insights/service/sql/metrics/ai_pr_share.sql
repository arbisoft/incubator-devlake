WITH
-- include: merged_prs
,
-- include: ai_prs
SELECT
  CAST((SELECT COUNT(*) FROM ai_prs) AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM merged_prs), 0) AS value,
  CAST((SELECT COUNT(*) FROM merged_prs) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM ai_prs) AS DOUBLE) AS numerator,
  CAST((SELECT COUNT(*) FROM merged_prs) AS DOUBLE) AS denominator
