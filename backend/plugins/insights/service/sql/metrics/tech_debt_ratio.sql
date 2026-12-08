SELECT
  CASE WHEN SUM(f.ncloc) > 0 THEN SUM(f.sqale_index) / (SUM(f.ncloc) * 30) * 100 END AS value,
  COUNT(DISTINCT f.project_key) AS n,
  SUM(f.sqale_index) AS numerator,
  SUM(f.ncloc) * 30 AS denominator
FROM cq_file_metrics f
JOIN project_mapping pm ON pm.`table` = 'cq_projects' AND pm.row_id = f.project_key
WHERE pm.project_name IN (@projects)