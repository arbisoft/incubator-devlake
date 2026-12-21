WITH successes AS (
  SELECT cp.duration_sec
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.finished_date >= @from
    AND cp.finished_date < @to
    AND cp.result = 'SUCCESS'
    AND cp.duration_sec > 0
),
ranked AS (
  SELECT duration_sec, ROW_NUMBER() OVER (ORDER BY duration_sec) AS rn, COUNT(*) OVER () AS c
  FROM successes
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.75) THEN duration_sec END) / 60 AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM ranked
