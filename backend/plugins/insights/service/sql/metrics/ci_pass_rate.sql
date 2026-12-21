WITH pipelines AS (
  SELECT cp.result
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.finished_date >= @from
    AND cp.finished_date < @to
    AND cp.result IN ('SUCCESS', 'FAILURE')
    AND LOWER(COALESCE(NULLIF(cp.original_result, ''), cp.original_status, '')) NOT IN ('cancelled', 'canceled', 'aborted', 'stopped')
)
SELECT
  CAST(COALESCE(SUM(result = 'SUCCESS'), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(result = 'SUCCESS'), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM pipelines
