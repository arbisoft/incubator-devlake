deploy_repos AS (
  SELECT pm.row_id AS id, r.url
  FROM project_mapping pm
  LEFT JOIN repos r ON r.id = pm.row_id
  WHERE pm.project_name IN (@projects) AND pm.`table` = 'repos'
),
prod_raw AS (
  SELECT
    cdc.cicd_scope_id AS scope_id,
    -- the project repo by id or else by URL, else the row's own repo when it is a known repo, else ''
    COALESCE(
      (SELECT dr.id FROM deploy_repos dr WHERE dr.id = cdc.repo_id LIMIT 1),
      (SELECT MIN(dr.id) FROM deploy_repos dr
        WHERE COALESCE(cdc.repo_url, '') <> ''
          AND dr.url IN (cdc.repo_url, CONCAT(cdc.repo_url, '.git'), TRIM(TRAILING '.git' FROM cdc.repo_url))),
      (SELECT r.id FROM repos r WHERE r.id = cdc.repo_id),
      ''
    ) AS repo_id,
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
    -- each real run is compared with the previous real run of its repo, cancelled runs sit apart and fold nothing
    LAG(r.finished) OVER w AS prev_finished,
    LAG(r.sha) OVER w AS prev_sha,
    LAG(r.result) OVER w AS prev_result
  FROM prod_raw r
  WINDOW w AS (PARTITION BY r.scope_id, r.env, r.repo_id, (r.result = 'SUCCESS' OR (r.result = 'FAILURE' AND r.cancelled = 0)) ORDER BY r.finished, r.deployment_commit_id)
),
prod_deployments AS (
  SELECT
    scope_id, repo_id, env, sha, deployment_id, deployment_commit_id, finished, result, cancelled,
    CASE
      WHEN result <> 'SUCCESS' THEN 0
      WHEN prev_result = 'SUCCESS' AND prev_sha = sha AND finished < prev_finished + INTERVAL 1 HOUR THEN 0
      ELSE 1
    END AS counted,
    CASE
      WHEN result <> 'FAILURE' OR cancelled = 1 THEN 0
      WHEN prev_result = 'FAILURE' AND prev_sha = sha AND finished < prev_finished + INTERVAL 1 HOUR THEN 0
      ELSE 1
    END AS failure_counted
  FROM prod_lag
)