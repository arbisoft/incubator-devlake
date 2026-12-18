prod_raw AS (
  SELECT
    cdc.cicd_scope_id AS scope_id,
    cdc.repo_id AS repo_id,
    LOWER(cdc.environment) AS env,
    cdc.commit_sha AS sha,
    cdc.cicd_deployment_id AS deployment_id,
    cdc.id AS deployment_commit_id,
    cdc.finished_date AS finished,
    cdc.result AS result,
    LOWER(COALESCE(cdc.original_result, '')) IN ('cancelled', 'canceled', 'aborted', 'stopped') AS cancelled
  FROM cicd_deployment_commits cdc
  JOIN project_mapping pm ON pm.row_id = cdc.cicd_scope_id AND pm.`table` = 'cicd_scopes'
  WHERE pm.project_name IN (@projects)
    AND cdc.finished_date >= @from - INTERVAL 14 DAY - INTERVAL 1 HOUR
    AND cdc.finished_date < @to
    AND LOWER(cdc.environment) REGEXP @prod_pattern
),
prod_lag AS (
  SELECT
    r.*,
    -- a success is only compared with earlier successes, a real failure with earlier real failures
    LAG(r.finished) OVER (PARTITION BY r.scope_id, r.env, r.sha, CASE WHEN r.result = 'SUCCESS' THEN 1 WHEN r.result = 'FAILURE' AND r.cancelled = 0 THEN 2 ELSE 0 END ORDER BY r.finished, r.deployment_commit_id) AS prev_finished
  FROM prod_raw r
),
prod_deployments AS (
  SELECT
    scope_id, repo_id, env, sha, deployment_id, deployment_commit_id, finished, result, cancelled,
    CASE
      WHEN result <> 'SUCCESS' THEN 0
      WHEN prev_finished IS NULL THEN 1
      WHEN finished >= prev_finished + INTERVAL 1 HOUR THEN 1
      ELSE 0
    END AS counted,
    CASE
      WHEN result <> 'FAILURE' OR cancelled = 1 THEN 0
      WHEN prev_finished IS NULL THEN 1
      WHEN finished >= prev_finished + INTERVAL 1 HOUR THEN 1
      ELSE 0
    END AS failure_counted
  FROM prod_lag
)