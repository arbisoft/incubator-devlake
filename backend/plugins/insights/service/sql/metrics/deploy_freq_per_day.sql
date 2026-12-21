WITH
-- include: prod_deployments
,
source_present AS (
  SELECT EXISTS (
    SELECT 1
    FROM cicd_deployment_commits cdc
    JOIN project_mapping pm ON pm.row_id = cdc.cicd_scope_id AND pm.`table` = 'cicd_scopes'
    WHERE pm.project_name IN (@projects)
      AND cdc.finished_date >= @from - INTERVAL 120 DAY
      AND cdc.finished_date < @to
  ) AS present
)
SELECT
  CASE WHEN (SELECT present FROM source_present) = 0 THEN NULL
    ELSE CAST(COALESCE(COUNT(DISTINCT CASE WHEN counted = 1 THEN deployment_id END), 0) AS DOUBLE) / NULLIF(TIMESTAMPDIFF(DAY, @from, @to), 0)
  END AS value,
  CAST(COALESCE(COUNT(DISTINCT CASE WHEN counted = 1 THEN deployment_id END), 0) AS SIGNED) AS n,
  CASE WHEN (SELECT present FROM source_present) = 0 THEN NULL
    ELSE CAST(COALESCE(COUNT(DISTINCT CASE WHEN counted = 1 THEN deployment_id END), 0) AS DOUBLE)
  END AS numerator,
  CASE WHEN (SELECT present FROM source_present) = 0 THEN NULL
    ELSE CAST(TIMESTAMPDIFF(DAY, @from, @to) AS DOUBLE)
  END AS denominator
FROM prod_deployments
WHERE finished >= @from
