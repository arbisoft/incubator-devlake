WITH
-- include: prod_deployments
,
-- include: merged_prs
,
-- include: ai_prs
,
-- include: incident_links
,
-- include: failed_deployments
,
reverted AS (
  SELECT m.id
  FROM merged_prs m
  JOIN pull_requests p ON p.id = m.id
  JOIN revert_prs rv ON rv.by_title = 1 AND rv.repo_id = p.base_repo_id AND rv.title = CONCAT('Revert "', p.title, '"')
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
