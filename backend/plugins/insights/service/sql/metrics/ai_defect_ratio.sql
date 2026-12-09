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
events AS (
  SELECT d.deployment_commit_id, d.finished AS t, 1 AS ord, d.counted, d.result, d.cancelled
  FROM prod_deployments d
  UNION ALL
  SELECT NULL, rv.merged_date, 0, NULL, NULL, NULL
  FROM revert_prs rv
),
with_next_revert AS (
  SELECT
    e.*,
    MIN(CASE WHEN e.ord = 0 THEN e.t END) OVER (ORDER BY e.t, e.ord ROWS BETWEEN CURRENT ROW AND UNBOUNDED FOLLOWING) AS next_revert
  FROM events e
),
failed_deployments AS (
  SELECT deployment_commit_id
  FROM with_next_revert
  WHERE ord = 1
    AND ((result = 'FAILURE' AND cancelled = 0)
      OR (counted = 1 AND next_revert IS NOT NULL AND next_revert <= t + INTERVAL 7 DAY))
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
