WITH sonar AS (
  SELECT DISTINCT pm.row_id AS project_key
  FROM project_mapping pm
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cq_projects'
),
open_vulns AS (
  SELECT q.severity
  FROM cq_issues q
  JOIN sonar s ON s.project_key = q.project_key
  WHERE q.type = 'VULNERABILITY'
    AND q.created_date <= @to
    AND NOT (COALESCE(q.status IN ('CLOSED', 'RESOLVED'), 0) AND COALESCE(q.updated_date <= @to, 0))
)
SELECT
  CASE WHEN (SELECT COUNT(*) FROM sonar) = 0 THEN NULL
    ELSE CAST((SELECT COUNT(*) FROM open_vulns WHERE severity IN ('BLOCKER', 'CRITICAL')) AS DOUBLE) END AS value,
  CAST((SELECT COUNT(*) FROM sonar) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
