WITH
-- include: bots
,
-- include: prod_deployments
,
-- include: merged_prs
,
-- include: ai_prs
,
durations AS (
  SELECT
    a.id IS NOT NULL AS is_ai,
    TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, p.merged_date) / 60 AS h
  FROM merged_prs p
  JOIN project_pr_metrics m ON m.id = p.id AND m.project_name IN (@projects)
  LEFT JOIN ai_prs a ON a.id = p.id
  WHERE m.first_commit_authored_date IS NOT NULL
    AND TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, p.merged_date) >= 0
),
rounds AS (
  SELECT m.id, 1 + COUNT(c.id) AS r
  FROM merged_prs m
  LEFT JOIN pull_request_comments c
    ON c.pull_request_id = m.id
    AND c.created_date < @to
    AND c.type = 'REVIEW'
    AND c.status = 'CHANGES_REQUESTED'
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
  GROUP BY m.id
),
p50_inputs AS (
  SELECT 'lead_time_p50_h' AS metric, is_ai, h AS v
  FROM durations
  UNION ALL
  SELECT 'review_rounds_p50', a.id IS NOT NULL, rd.r
  FROM rounds rd
  LEFT JOIN ai_prs a ON a.id = rd.id
  UNION ALL
  SELECT 'pr_size_loc_p50', a.id IS NOT NULL, p.loc
  FROM merged_prs p
  LEFT JOIN ai_prs a ON a.id = p.id
),
p50_ranked AS (
  SELECT
    metric, is_ai, v,
    ROW_NUMBER() OVER (PARTITION BY metric, is_ai ORDER BY v) AS rn,
    COUNT(*) OVER (PARTITION BY metric, is_ai) AS c
  FROM p50_inputs
),
p50 AS (
  SELECT
    metric,
    MAX(CASE WHEN is_ai = 1 AND rn = CEIL(c * 0.5) THEN v END) AS ai,
    MAX(CASE WHEN is_ai = 0 AND rn = CEIL(c * 0.5) THEN v END) AS other,
    COALESCE(MAX(CASE WHEN is_ai = 1 THEN c END), 0) AS ai_n,
    COALESCE(MAX(CASE WHEN is_ai = 0 THEN c END), 0) AS other_n
  FROM p50_ranked
  GROUP BY metric
),
p50_metrics AS (
  SELECT 1 AS ord, 'lead_time_p50_h' AS metric
  UNION ALL SELECT 4, 'review_rounds_p50'
  UNION ALL SELECT 5, 'pr_size_loc_p50'
),
first_review AS (
  SELECT m.id, MIN(c.created_date) AS first_at
  FROM merged_prs m
  JOIN pull_request_comments c ON c.pull_request_id = m.id
  WHERE c.type = 'REVIEW'
    AND c.created_date < @to
    AND c.account_id <> m.author_id
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
  GROUP BY m.id
),
rework_commits AS (
  SELECT
    f.id,
    a.id IS NOT NULL AS is_ai,
    prc.commit_authored_date > f.first_at AS after_review
  FROM first_review f
  JOIN pull_request_commits prc ON prc.pull_request_id = f.id
  LEFT JOIN ai_prs a ON a.id = f.id
  WHERE COALESCE(prc.commit_author_name, '') NOT LIKE '%[bot]%'
    AND COALESCE(prc.commit_author_email, '') NOT LIKE '%[bot]%'
),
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
)
SELECT u.metric AS metric, u.ai AS ai, u.other AS other, u.ai_n AS ai_n, u.other_n AS other_n
FROM (
  SELECT
    pm.ord AS ord,
    pm.metric AS metric,
    CAST(p.ai AS DOUBLE) AS ai,
    CAST(p.other AS DOUBLE) AS other,
    CAST(COALESCE(p.ai_n, 0) AS SIGNED) AS ai_n,
    CAST(COALESCE(p.other_n, 0) AS SIGNED) AS other_n
  FROM p50_metrics pm
  LEFT JOIN p50 p ON p.metric = pm.metric
  UNION ALL
  SELECT
    2,
    'rework',
    CAST(SUM(is_ai = 1 AND after_review = 1) AS DOUBLE) / NULLIF(SUM(is_ai = 1), 0),
    CAST(SUM(is_ai = 0 AND after_review = 1) AS DOUBLE) / NULLIF(SUM(is_ai = 0), 0),
    CAST(COUNT(DISTINCT CASE WHEN is_ai = 1 THEN id END) AS SIGNED),
    CAST(COUNT(DISTINCT CASE WHEN is_ai = 0 THEN id END) AS SIGNED)
  FROM rework_commits
  UNION ALL
  SELECT
    3,
    'failed_deploy_per_100',
    CAST(SUM(is_ai = 1 AND defective) AS DOUBLE) / NULLIF(SUM(is_ai = 1), 0) * 100,
    CAST(SUM(is_ai = 0 AND defective) AS DOUBLE) / NULLIF(SUM(is_ai = 0), 0) * 100,
    CAST(COALESCE(SUM(is_ai = 1), 0) AS SIGNED),
    CAST(COALESCE(SUM(is_ai = 0), 0) AS SIGNED)
  FROM flagged
) u
ORDER BY u.ord
