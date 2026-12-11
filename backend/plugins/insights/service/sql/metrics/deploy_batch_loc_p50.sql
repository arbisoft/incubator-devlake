WITH
-- include: prod_deployments
,
batch AS (
  SELECT d.deployment_commit_id, SUM(p.additions + p.deletions) AS loc
  FROM prod_deployments d
  JOIN project_pr_metrics m ON m.deployment_commit_id = d.deployment_commit_id AND m.project_name IN (@projects)
  JOIN pull_requests p ON p.id = m.id
  WHERE d.counted = 1
    AND d.finished >= @from
  GROUP BY d.deployment_commit_id
),
ranked AS (
  SELECT loc, ROW_NUMBER() OVER (ORDER BY loc) AS rn, COUNT(*) OVER () AS c
  FROM batch
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.5) THEN loc END) AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM ranked
