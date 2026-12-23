WITH
-- include: prod_deployments
,
native AS (
  SELECT COUNT(*) AS c
  FROM project_incident_deployment_relationships
  WHERE project_name IN (@projects)
),
events AS (
  SELECT
    deployment_commit_id, deployment_id, scope_id, env, finished, counted,
    failure_counted = 1 AND finished >= @from AS is_failure,
    -- successes seen so far, newest first, a failure shares its group with the next success after it
    SUM(counted) OVER (PARTITION BY scope_id, env ORDER BY finished DESC, counted ROWS UNBOUNDED PRECEDING) AS grp
  FROM prod_deployments
  WHERE counted = 1 OR failure_counted = 1
),
next_success AS (
  SELECT
    deployment_commit_id, deployment_id, finished, is_failure,
    MIN(CASE WHEN counted = 1 THEN finished END) OVER (PARTITION BY scope_id, env, grp) AS next_success
  FROM events
),
recovered AS (
  SELECT deployment_commit_id, deployment_id, finished, MIN(next_success) AS next_success
  FROM next_success
  WHERE is_failure = 1 AND next_success IS NOT NULL
  GROUP BY deployment_commit_id, deployment_id, finished
),
first_failed AS (
  SELECT
    r.*,
    -- one recovery per release, taken from its earliest failed row
    ROW_NUMBER() OVER (PARTITION BY r.deployment_id ORDER BY r.finished, r.deployment_commit_id) AS rn
  FROM recovered r
),
hours AS (
  SELECT TIMESTAMPDIFF(MINUTE, r.finished, r.next_success) / 60 AS h
  FROM first_failed r
  CROSS JOIN native nt
  WHERE nt.c = 0 AND r.rn = 1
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
