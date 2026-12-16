-- needs prod_deployments included before it
native AS (
  SELECT COUNT(*) AS c
  FROM project_incident_deployment_relationships
  WHERE project_name IN (@projects)
),
revert_prs AS (
  SELECT p.base_repo_id AS repo_id, p.title, p.merged_date, p.title LIKE 'Revert %' AS by_title
  FROM pull_requests p
  JOIN project_mapping pm ON pm.row_id = p.base_repo_id AND pm.`table` = 'repos'
  WHERE pm.project_name IN (@projects)
    AND p.merged_date >= @from
    AND p.merged_date < @to
    AND (p.title LIKE 'Revert %' OR p.head_ref LIKE 'hotfix/%' OR p.head_ref LIKE 'revert-%')
),
fd_events AS (
  SELECT repo_id, finished, 0 AS is_revert
  FROM prod_deployments
  WHERE counted = 1
  UNION ALL
  SELECT repo_id, merged_date, 1
  FROM revert_prs
),
fd_latest AS (
  SELECT
    e.*,
    -- the newest counted deployment of the same repo up to this event, a revert sorts before a deployment at the same time
    MAX(CASE WHEN is_revert = 0 THEN finished END) OVER (PARTITION BY repo_id ORDER BY finished, is_revert DESC ROWS UNBOUNDED PRECEDING) AS latest_deploy_at,
    -- the same over every repo, for deployments with no known repo
    MAX(CASE WHEN is_revert = 0 THEN finished END) OVER (ORDER BY finished, is_revert DESC ROWS UNBOUNDED PRECEDING) AS latest_any_at
  FROM fd_events e
),
reverted_deployments AS (
  SELECT DISTINCT repo_id, latest_deploy_at
  FROM fd_latest
  WHERE is_revert = 1
    AND latest_deploy_at >= finished - INTERVAL 7 DAY
),
fd_reverted_any AS (
  -- only a revert that matched no deployment of its own repo falls back to the latest deployment of any repo
  SELECT DISTINCT latest_any_at AS latest_deploy_at
  FROM fd_latest
  WHERE is_revert = 1
    AND latest_any_at >= finished - INTERVAL 7 DAY
    AND (latest_deploy_at IS NULL OR latest_deploy_at < finished - INTERVAL 7 DAY)
),
failed_deployments AS (
  SELECT d.deployment_commit_id
  FROM prod_deployments d
  CROSS JOIN native nt
  WHERE nt.c = 0
    AND (d.failure_counted = 1
      OR (d.counted = 1 AND d.repo_id <> '' AND EXISTS (
        SELECT 1 FROM reverted_deployments rd WHERE rd.repo_id = d.repo_id AND rd.latest_deploy_at = d.finished
      ))
      OR (d.counted = 1 AND d.repo_id = '' AND EXISTS (
        SELECT 1 FROM fd_reverted_any ra WHERE ra.latest_deploy_at = d.finished
      )))
  UNION ALL
  -- linked incidents replace the CI rule, as in change_failure_rate
  SELECT d.deployment_commit_id
  FROM prod_deployments d
  CROSS JOIN native nt
  WHERE nt.c > 0
    AND d.counted = 1
    AND EXISTS (
      SELECT 1 FROM project_incident_deployment_relationships r
      WHERE r.project_name IN (@projects) AND r.deployment_id = d.deployment_id
    )
)
