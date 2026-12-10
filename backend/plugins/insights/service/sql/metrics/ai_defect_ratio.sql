WITH
-- include: prod_deployments
,
-- include: merged_prs
,
-- include: ai_prs
,
revert_prs AS (
  SELECT p.title, p.merged_date, p.title LIKE 'Revert %' AS by_title
  FROM pull_requests p
  JOIN project_mapping pm ON pm.row_id = p.base_repo_id AND pm.`table` = 'repos'
  WHERE pm.project_name IN (@projects)
    AND p.merged_date >= @from
    AND p.merged_date < @to
    AND (p.title LIKE 'Revert %' OR p.head_ref LIKE 'hotfix/%' OR p.head_ref LIKE 'revert-%')
),
fd_events AS (
  SELECT deployment_commit_id, finished, failure_counted, counted, 0 AS is_revert
  FROM prod_deployments
  WHERE counted = 1 OR failure_counted = 1
  UNION ALL
  SELECT NULL, merged_date, 0, 0, 1
  FROM revert_prs
),
fd_groups AS (
  SELECT
    e.*,
    -- reverts seen so far, newest first, a deployment shares its group with the next revert after it
    SUM(is_revert) OVER (ORDER BY finished DESC, is_revert ROWS UNBOUNDED PRECEDING) AS grp
  FROM fd_events e
),
fd_next AS (
  SELECT g.*, MIN(CASE WHEN is_revert = 1 THEN finished END) OVER (PARTITION BY grp) AS next_revert_at
  FROM fd_groups g
),
failed_deployments AS (
  SELECT deployment_commit_id
  FROM fd_next
  WHERE is_revert = 0
    AND (failure_counted = 1
      OR (counted = 1 AND next_revert_at <= finished + INTERVAL 7 DAY))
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
