WITH runs AS (
  SELECT cp.cicd_scope_id, pc.commit_sha, cp.name, COUNT(*) AS c
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  JOIN cicd_pipeline_commits pc ON pc.pipeline_id = cp.id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.name <> cp.id
    AND cp.finished_date >= @from
    AND cp.finished_date < @to
  GROUP BY cp.cicd_scope_id, pc.commit_sha, cp.name
)
SELECT
  CAST(COALESCE(SUM(c > 1), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(c > 1), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM runs
