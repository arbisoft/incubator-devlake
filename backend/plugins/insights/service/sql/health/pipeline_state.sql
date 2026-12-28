WITH sharing AS (
  -- this project and every project sharing a scope with it, whose pipelines rewrite the same rows
  SELECT @project AS project_name
  UNION ALL
  SELECT other.project_name
  -- start from this project's scopes, the optimizer may start from every project's
  FROM project_mapping mine
  STRAIGHT_JOIN project_mapping other ON other.`table` = mine.`table` AND other.row_id = mine.row_id
  WHERE mine.project_name = @project
),
runs AS (
  -- one scan for all columns: status has no index, and a running rerun keeps its old finished_at
  SELECT b.project_name = @project AS own, p.status, MAX(p.finished_at) AS finished_at
  FROM _devlake_blueprints b
  STRAIGHT_JOIN _devlake_pipelines p ON p.blueprint_id = b.id
  WHERE b.project_name IN (SELECT project_name FROM sharing)
    AND p.status IN ('TASK_RUNNING', 'TASK_COMPLETED', 'TASK_PARTIAL', 'TASK_FAILED', 'TASK_CANCELLED')
  GROUP BY own, p.status
)
SELECT
  EXISTS (SELECT 1 FROM runs WHERE status = 'TASK_RUNNING') AS running,
  (SELECT MAX(finished_at) FROM runs WHERE status <> 'TASK_RUNNING') AS data_finished_at,
  lf.finished_at AS last_finished_at,
  lf.status AS last_status
FROM (SELECT 1 AS one) base
LEFT JOIN (
  SELECT finished_at, status
  FROM runs
  WHERE own AND status <> 'TASK_RUNNING' AND finished_at IS NOT NULL
  ORDER BY finished_at DESC
  LIMIT 1
) lf ON TRUE
