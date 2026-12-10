SELECT
  (
    SELECT COUNT(*)
    FROM _devlake_pipelines p
    JOIN _devlake_blueprints b ON b.id = p.blueprint_id
    WHERE b.project_name = @project
      AND p.status IN ('TASK_RUNNING', 'TASK_RERUN')
  ) AS running,
  lf.finished_at AS last_finished_at,
  lf.status AS last_status
FROM (SELECT 1 AS one) base
LEFT JOIN (
  SELECT p.finished_at, p.status
  FROM _devlake_pipelines p
  JOIN _devlake_blueprints b ON b.id = p.blueprint_id
  WHERE b.project_name = @project
    AND p.status IN ('TASK_COMPLETED', 'TASK_PARTIAL', 'TASK_FAILED', 'TASK_CANCELLED')
    AND p.finished_at IS NOT NULL
  ORDER BY p.finished_at DESC
  LIMIT 1
) lf ON TRUE
