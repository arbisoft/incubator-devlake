SELECT
  CASE WHEN COUNT(*) > 0 THEN SUM(c.committed_date < @to - INTERVAL 30 DAY) / COUNT(*) END AS value,
  COUNT(*) AS n,
  COALESCE(SUM(c.committed_date < @to - INTERVAL 30 DAY), 0) AS numerator,
  COUNT(*) AS denominator
FROM refs r
JOIN project_mapping pm ON pm.`table` = 'repos' AND pm.row_id = r.repo_id
JOIN commits c ON c.sha = r.commit_sha
WHERE pm.project_name IN (@projects)
  AND r.ref_type = 'BRANCH'
  AND COALESCE(r.is_default, 0) = 0
  AND c.committed_date >= @to - INTERVAL 180 DAY
  AND c.committed_date < @to