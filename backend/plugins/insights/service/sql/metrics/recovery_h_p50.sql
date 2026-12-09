WITH
-- include: prod_deployments
,
native AS (
  SELECT COUNT(*) AS c
  FROM project_incident_deployment_relationships
  WHERE project_name IN (@projects)
),
successes AS (
  SELECT scope_id, env, finished FROM prod_deployments WHERE counted = 1
),
failures AS (
  SELECT deployment_commit_id, scope_id, env, finished
  FROM prod_deployments
  WHERE result = 'FAILURE' AND cancelled = 0 AND finished >= @from
),
recovered AS (
  SELECT f.deployment_commit_id, f.finished, MIN(s.finished) AS next_success
  FROM failures f
  JOIN successes s ON s.scope_id = f.scope_id AND s.env = f.env AND s.finished > f.finished
  GROUP BY f.deployment_commit_id, f.finished
),
hours AS (
  SELECT TIMESTAMPDIFF(MINUTE, r.finished, r.next_success) / 60 AS h
  FROM recovered r
  CROSS JOIN native nt
  WHERE nt.c = 0
  UNION ALL
  SELECT TIMESTAMPDIFF(MINUTE, i.created_date, i.resolution_date) / 60 AS h
  FROM incidents i
  JOIN project_incident_deployment_relationships rel ON rel.id = i.id AND rel.project_name IN (@projects)
  CROSS JOIN native nt
  WHERE nt.c > 0
    AND i.created_date IS NOT NULL
    AND i.resolution_date >= @from
    AND i.resolution_date < @to
),
ranked AS (
  SELECT h, ROW_NUMBER() OVER (ORDER BY h) AS rn, COUNT(*) OVER () AS c
  FROM hours
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.5) THEN h END) AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM ranked
