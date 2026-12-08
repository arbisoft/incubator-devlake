SELECT
  CASE WHEN SUM(f.num_of_lines) > 0 THEN SUM(f.duplicated_lines) / SUM(f.num_of_lines) * 100 END AS value,
  COUNT(DISTINCT f.project_key) AS n,
  SUM(f.duplicated_lines) AS numerator,
  SUM(f.num_of_lines) AS denominator
FROM cq_file_metrics f
JOIN project_mapping pm ON pm.`table` = 'cq_projects' AND pm.row_id = f.project_key
WHERE pm.project_name IN (@projects)