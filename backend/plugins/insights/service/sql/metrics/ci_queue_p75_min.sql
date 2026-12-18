WITH pipelines AS (
  SELECT cp.queued_duration_sec AS q
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.finished_date >= @from
    AND cp.finished_date < @to
),
totals AS (
  SELECT COUNT(*) AS total FROM pipelines
),
reporting AS (
  SELECT q, ROW_NUMBER() OVER (ORDER BY q) AS rn, COUNT(*) OVER () AS c
  FROM pipelines
  WHERE q > 0
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.75) AND c * 2 >= t.total THEN q END) / 60 AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM totals t
LEFT JOIN reporting ON 1 = 1
