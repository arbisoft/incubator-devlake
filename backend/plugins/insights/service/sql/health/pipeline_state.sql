SELECT
  (
    SELECT COUNT(*)
    FROM _devlake_pipelines p
    JOIN _devlake_blueprints b ON b.id = p.blueprint_id
    WHERE p.status = 'TASK_RUNNING'
      AND (
        b.project_name = @project
        -- a pipeline of a project sharing a scope rewrites that scope's rows too
        OR b.project_name IN (
          SELECT other.project_name
          FROM project_mapping mine
          JOIN project_mapping other ON other.`table` = mine.`table` AND other.row_id = mine.row_id
          WHERE mine.project_name = @project
        )
      )
  ) AS running,
  (
    SELECT MAX(p.finished_at)
    FROM _devlake_pipelines p
    JOIN _devlake_blueprints b ON b.id = p.blueprint_id
    WHERE p.status IN ('TASK_COMPLETED', 'TASK_PARTIAL', 'TASK_FAILED', 'TASK_CANCELLED')
      AND p.finished_at IS NOT NULL
      AND (
        b.project_name = @project
        -- a finish of a project sharing a scope changes this project's rows too
        OR b.project_name IN (
          SELECT other.project_name
          FROM project_mapping mine
          JOIN project_mapping other ON other.`table` = mine.`table` AND other.row_id = mine.row_id
          WHERE mine.project_name = @project
        )
      )
  ) AS data_finished_at,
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
