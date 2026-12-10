prod_raw AS (
  SELECT
    cdc.cicd_scope_id AS scope_id,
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
    AND LOWER(cdc.environment) REGEXP @prod_pattern
    AND cdc.finished_date >= @from - INTERVAL 120 DAY
    AND cdc.finished_date < @to
),
prod_deployments AS (
  SELECT
    r.scope_id, r.env, r.sha, r.deployment_id, r.deployment_commit_id, r.finished, r.result, r.cancelled,
    CASE
      WHEN r.result <> 'SUCCESS' THEN 0
      WHEN LAG(r.finished) OVER same_sha IS NULL THEN 1
      WHEN r.finished >= LAG(r.finished) OVER same_sha + INTERVAL 1 HOUR THEN 1
      ELSE 0
    END AS counted,
    CASE
      WHEN r.result <> 'FAILURE' OR r.cancelled = 1 THEN 0
      WHEN LAG(r.finished) OVER failure_run IS NULL THEN 1
      WHEN r.finished >= LAG(r.finished) OVER failure_run + INTERVAL 1 HOUR THEN 1
      ELSE 0
    END AS failure_counted
  FROM prod_raw r
  -- result is in the partition so a success is only compared with earlier successes
  WINDOW same_sha AS (PARTITION BY r.scope_id, r.env, r.sha, r.result ORDER BY r.finished, r.deployment_commit_id),
  -- cancelled rows are partitioned apart so only real failures are compared
  failure_run AS (PARTITION BY r.scope_id, r.env, r.sha, r.result, r.cancelled ORDER BY r.finished, r.deployment_commit_id)
)
