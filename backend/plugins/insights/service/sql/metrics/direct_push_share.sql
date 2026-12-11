WITH commits_in_window AS (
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
)
SELECT
  CAST(COALESCE(SUM(i.sha IS NULL AND mc.sha IS NULL), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(i.sha IS NULL AND mc.sha IS NULL), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM commits_in_window cm
LEFT JOIN in_pr i ON i.sha = cm.sha
LEFT JOIN merge_commits mc ON mc.sha = cm.sha
