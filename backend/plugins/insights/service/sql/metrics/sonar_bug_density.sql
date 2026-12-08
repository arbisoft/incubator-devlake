SELECT
  CASE WHEN SUM(f.ncloc) > 0 THEN SUM(f.bugs) / SUM(f.ncloc) * 1000 END AS value,
  COUNT(DISTINCT f.project_key) AS n,
  SUM(f.bugs) AS numerator,
  SUM(f.ncloc) AS denominator
FROM cq_file_metrics f
JOIN project_mapping pm ON pm.`table` = 'cq_projects' AND pm.row_id = f.project_key
WHERE pm.project_name IN (@projects)