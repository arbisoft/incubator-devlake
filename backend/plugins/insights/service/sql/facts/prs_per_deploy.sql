WITH
-- include: prod_deployments
,
-- include: merged_prs
,
deploys AS (
  SELECT COUNT(DISTINCT deployment_id) AS c
  FROM prod_deployments
  WHERE counted = 1
    AND finished >= @from
    AND finished < @to
)
SELECT
  CAST((SELECT COUNT(*) FROM merged_prs) AS DOUBLE) / NULLIF((SELECT c FROM deploys), 0) AS value,
  CAST((SELECT c FROM deploys) AS SIGNED) AS n,
  CAST((SELECT COUNT(*) FROM merged_prs) AS DOUBLE) AS numerator,
  CAST((SELECT c FROM deploys) AS DOUBLE) AS denominator
