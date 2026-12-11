WITH
-- include: prod_deployments
,
prod_first AS (
  SELECT sha, MIN(finished) AS ts
  FROM prod_deployments
  WHERE counted = 1 AND finished >= @from
  GROUP BY sha
),
staging_first AS (
  SELECT cdc.commit_sha AS sha, MIN(cdc.finished_date) AS ts
  FROM project_mapping pm
  JOIN cicd_deployment_commits cdc ON cdc.cicd_scope_id = pm.row_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cdc.finished_date >= @from - INTERVAL 60 DAY
    AND cdc.finished_date < @to
    AND cdc.result = 'SUCCESS'
    AND LOWER(cdc.environment) REGEXP 'stag|dev|qa|uat|test|demo'
    AND NOT (LOWER(cdc.environment) REGEXP @prod_pattern)
  GROUP BY cdc.commit_sha
),
ranked AS (
  SELECT
    TIMESTAMPDIFF(MINUTE, s.ts, p.ts) / 60 AS hours,
    ROW_NUMBER() OVER (ORDER BY TIMESTAMPDIFF(MINUTE, s.ts, p.ts)) AS rn,
    COUNT(*) OVER () AS c
  FROM prod_first p
  JOIN staging_first s ON s.sha = p.sha
  WHERE p.ts >= s.ts
)
SELECT
  MAX(CASE WHEN rn = CEIL(c * 0.5) THEN hours END) AS value,
  CAST(COALESCE(MAX(c), 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
FROM ranked
