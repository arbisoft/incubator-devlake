WITH per_sonar_project AS (
  SELECT
    f.project_key,
    SUM(f.lines_to_cover) AS lines_to_cover,
    SUM(f.uncovered_lines) AS uncovered_lines,
    MAX(f.coverage) AS best_coverage
  FROM cq_file_metrics f
  JOIN project_mapping pm ON pm.`table` = 'cq_projects' AND pm.row_id = f.project_key
  WHERE pm.project_name IN @projects
  GROUP BY f.project_key
)
SELECT
  CASE WHEN SUM(lines_to_cover) > 0 THEN (1 - SUM(uncovered_lines) / SUM(lines_to_cover)) * 100 END AS value, -- line coverage: DevLake stores no condition counts
  COUNT(*) AS n,
  SUM(lines_to_cover) - SUM(uncovered_lines) AS numerator,
  SUM(lines_to_cover) AS denominator
FROM per_sonar_project
WHERE best_coverage > 0