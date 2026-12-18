WITH sonar AS (
  SELECT DISTINCT pm.row_id AS project_key
  FROM project_mapping pm
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cq_projects'
),
open_vulns AS (
  SELECT DATEDIFF(@to, q.created_date) AS age
  FROM cq_issues q
  JOIN sonar s ON s.project_key = q.project_key
  WHERE q.type = 'VULNERABILITY'
    AND q.created_date <= @to
    AND NOT (COALESCE(q.status IN ('CLOSED', 'RESOLVED'), 0) AND COALESCE(q.updated_date <= @to, 0))
),
ranked AS (
  SELECT age, ROW_NUMBER() OVER (ORDER BY age) AS rn, COUNT(*) OVER () AS c
  FROM open_vulns
)
SELECT
  CASE WHEN s.n = 0 THEN NULL
    ELSE CAST(COALESCE(MAX(CASE WHEN r.rn = CEIL(r.c * 0.9) THEN r.age END), 0) AS DOUBLE) END AS value,
  CAST(s.n AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM (SELECT COUNT(*) AS n FROM sonar) s
LEFT JOIN ranked r ON 1 = 1
GROUP BY s.n
