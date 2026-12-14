WITH
-- include: bots
,
-- include: merged_prs
,
commits_in_window AS (
  SELECT DISTINCT c.sha
  FROM project_mapping pm
  JOIN repo_commits rc ON rc.repo_id = pm.row_id
  JOIN commits c ON c.sha = rc.commit_sha
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND c.authored_date >= @from
    AND c.authored_date < @to
    AND NOT (COALESCE(c.author_name, '') LIKE '%[bot]%' OR COALESCE(c.author_email, '') LIKE '%[bot]%')
),
in_pr AS (
  SELECT prc.commit_sha AS sha
  FROM project_mapping pm
  JOIN pull_requests p ON p.base_repo_id = pm.row_id
  JOIN pull_request_commits prc ON prc.pull_request_id = p.id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND p.created_date >= @from - INTERVAL 180 DAY
    AND p.created_date < @to
  GROUP BY prc.commit_sha
),
merge_commits AS (
  SELECT p.merge_commit_sha AS sha
  FROM project_mapping pm
  JOIN pull_requests p ON p.base_repo_id = pm.row_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND p.merged_date >= @from - INTERVAL 7 DAY
    AND p.merged_date < @to
    AND p.merge_commit_sha <> ''
  GROUP BY p.merge_commit_sha
),
pushes AS (
  SELECT COALESCE(SUM(i.sha IS NULL AND mc.sha IS NULL), 0) AS direct
  FROM commits_in_window cm
  LEFT JOIN in_pr i ON i.sha = cm.sha
  LEFT JOIN merge_commits mc ON mc.sha = cm.sha
),
approvals AS (
  SELECT m.id, COUNT(DISTINCT c.account_id) AS approvers
  FROM merged_prs m
  JOIN pull_request_comments c ON c.pull_request_id = m.id
  WHERE c.type = 'REVIEW'
    AND c.status = 'APPROVED'
    AND c.created_date < m.merged_date
    AND c.account_id <> m.author_id
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
  GROUP BY m.id
),
merged AS (
  SELECT
    COUNT(*) AS prs,
    COALESCE(SUM(COALESCE(a.approvers, 0) = 0), 0) AS unapproved,
    AVG(COALESCE(a.approvers, 0)) AS mean_approvers
  FROM merged_prs m
  LEFT JOIN approvals a ON a.id = m.id
)
SELECT
  CAST(pushes.direct AS SIGNED) AS direct_pushes,
  CAST(merged.prs AS SIGNED) AS merged_prs,
  CAST(merged.unapproved AS SIGNED) AS merged_without_approval,
  CAST(merged.mean_approvers AS DOUBLE) AS mean_approvers
FROM pushes
CROSS JOIN merged
