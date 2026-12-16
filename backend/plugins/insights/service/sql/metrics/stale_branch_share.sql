WITH project_refs AS (
  SELECT
    r.repo_id,
    CASE WHEN r.name LIKE 'origin/%' THEN SUBSTRING(r.name, 8) ELSE r.name END AS branch,
    COALESCE(r.is_default, 0) AS is_default,
    r.commit_sha,
    r.updated_at
  FROM refs r
  JOIN project_mapping pm ON pm.`table` = 'repos' AND pm.row_id = r.repo_id
  WHERE pm.project_name IN @projects
    AND r.ref_type = 'BRANCH'
),
live_refs AS (
  SELECT p.repo_id, p.branch, p.is_default, p.commit_sha
  FROM project_refs p
  JOIN (SELECT repo_id, MAX(updated_at) AS last_seen FROM project_refs GROUP BY repo_id) l ON l.repo_id = p.repo_id
  WHERE l.last_seen IS NULL OR p.updated_at >= l.last_seen - INTERVAL 1 HOUR
),
branches AS (
  SELECT b.repo_id, b.branch, MAX(c.committed_date) AS head_date
  FROM live_refs b
  JOIN commits c ON c.sha = b.commit_sha
  WHERE NOT EXISTS (
    SELECT 1 FROM live_refs d WHERE d.repo_id = b.repo_id AND d.branch = b.branch AND d.is_default = 1
  )
  GROUP BY b.repo_id, b.branch
)
SELECT
  CASE WHEN COUNT(*) > 0 THEN SUM(head_date < @to - INTERVAL 30 DAY) / COUNT(*) END AS value,
  COUNT(*) AS n,
  COALESCE(SUM(head_date < @to - INTERVAL 30 DAY), 0) AS numerator,
  COUNT(*) AS denominator
FROM branches
WHERE head_date >= @to - INTERVAL 180 DAY
  AND head_date < @to