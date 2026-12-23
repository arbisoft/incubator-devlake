WITH
-- include: prod_deployments
,
-- include: merged_prs
,
-- include: ai_prs
,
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
  WHERE d.failure_counted = 1
    OR (d.counted = 1 AND d.repo_id <> '' AND EXISTS (
      SELECT 1 FROM reverted_deployments rd WHERE rd.repo_id = d.repo_id AND rd.latest_deploy_at = d.finished
    ))
    OR (d.counted = 1 AND d.repo_id = '' AND EXISTS (
      SELECT 1 FROM fd_reverted_any ra WHERE ra.latest_deploy_at = d.finished
    ))
),
reverted AS (
  SELECT m.id
  FROM merged_prs m
  JOIN pull_requests p ON p.id = m.id
  JOIN revert_prs rv ON rv.by_title = 1 AND INSTR(rv.title, p.title) > 0
  WHERE p.title <> ''
  GROUP BY m.id
  HAVING MAX(rv.merged_date > m.merged_date) = 1
),
flagged AS (
  SELECT
    a.id IS NOT NULL AS is_ai,
    fd.deployment_commit_id IS NOT NULL OR rd.id IS NOT NULL AS defective
  FROM merged_prs m
  LEFT JOIN ai_prs a ON a.id = m.id
  LEFT JOIN project_pr_metrics pr ON pr.id = m.id AND pr.project_name IN (@projects)
  LEFT JOIN failed_deployments fd ON fd.deployment_commit_id = pr.deployment_commit_id
  LEFT JOIN reverted rd ON rd.id = m.id
),
sides AS (
  SELECT
    COALESCE(SUM(is_ai = 1), 0) AS ai_n,
    COALESCE(SUM(is_ai = 1 AND defective), 0) AS ai_bad,
    COALESCE(SUM(is_ai = 0), 0) AS other_n,
    COALESCE(SUM(is_ai = 0 AND defective), 0) AS other_bad
  FROM flagged
)
SELECT
  (ai_bad / NULLIF(ai_n, 0)) / NULLIF(other_bad / NULLIF(other_n, 0), 0) AS value,
  CAST(LEAST(ai_n, other_n) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM sides
