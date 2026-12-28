WITH
-- include: prod_deployments
,
native AS (
  SELECT COUNT(*) AS c
  FROM project_incident_deployment_relationships
  WHERE project_name IN (@projects)
),
revert_prs AS (
  SELECT p.base_repo_id AS repo_id, p.merged_date
  FROM pull_requests p
  JOIN project_mapping pm ON pm.row_id = p.base_repo_id AND pm.`table` = 'repos'
  WHERE pm.project_name IN (@projects)
    AND p.merged_date >= @from
    AND p.merged_date < @to
    AND (p.title LIKE 'Revert %' OR p.head_ref LIKE 'hotfix/%' OR p.head_ref LIKE 'revert-%')
),
windowed AS (
  SELECT deployment_id, repo_id, finished, failure_counted, counted
  FROM prod_deployments
  WHERE finished >= @from
    AND (counted = 1 OR failure_counted = 1)
),
repo_events AS (
  SELECT repo_id, finished, 0 AS is_revert
  FROM prod_deployments
  WHERE counted = 1
  UNION ALL
  SELECT repo_id, merged_date, 1
  FROM revert_prs
),
latest_before_revert AS (
  SELECT
    e.*,
    -- the newest counted deployment of the same repo up to this event, a revert sorts before a deployment at the same time
    MAX(CASE WHEN is_revert = 0 THEN finished END) OVER (PARTITION BY repo_id ORDER BY finished, is_revert DESC ROWS UNBOUNDED PRECEDING) AS latest_deploy_at,
    -- the same over every repo, for deployments with no known repo
    MAX(CASE WHEN is_revert = 0 THEN finished END) OVER (ORDER BY finished, is_revert DESC ROWS UNBOUNDED PRECEDING) AS latest_any_at
  FROM repo_events e
),
reverted_deployments AS (
  SELECT DISTINCT repo_id, latest_deploy_at
  FROM latest_before_revert
  WHERE is_revert = 1
    AND latest_deploy_at >= finished - INTERVAL 7 DAY
),
reverted_any AS (
  -- only a revert that matched no deployment of its own repo falls back to the latest deployment of any repo
  SELECT DISTINCT latest_any_at AS latest_deploy_at
  FROM latest_before_revert
  WHERE is_revert = 1
    AND latest_any_at >= finished - INTERVAL 7 DAY
    AND (latest_deploy_at IS NULL OR latest_deploy_at < finished - INTERVAL 7 DAY)
),
flagged AS (
  SELECT
    d.deployment_id,
    CASE
      WHEN nt.c > 0 THEN d.counted = 1
      ELSE d.counted = 1 OR d.failure_counted = 1
    END AS in_denominator,
    CASE
      WHEN nt.c > 0 THEN d.counted = 1 AND EXISTS (
        SELECT 1 FROM project_incident_deployment_relationships r
        WHERE r.project_name IN (@projects) AND r.deployment_id = d.deployment_id
      )
      ELSE d.failure_counted = 1
        OR (d.counted = 1 AND d.repo_id <> '' AND EXISTS (
          SELECT 1 FROM reverted_deployments rd WHERE rd.repo_id = d.repo_id AND rd.latest_deploy_at = d.finished
        ))
        OR (d.counted = 1 AND d.repo_id = '' AND EXISTS (
          SELECT 1 FROM reverted_any ra WHERE ra.latest_deploy_at = d.finished
        ))
    END AS is_failure
  FROM windowed d
  CROSS JOIN native nt
),
per_deployment AS (
  SELECT deployment_id, MAX(is_failure) AS is_failure
  FROM flagged
  WHERE in_denominator = 1
  GROUP BY deployment_id
)
SELECT
  CAST(COALESCE(SUM(is_failure), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(is_failure), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM per_deployment
