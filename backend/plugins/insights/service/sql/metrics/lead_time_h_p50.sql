WITH
-- include: prod_deployments
,
deployed AS (
  SELECT
    TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, m.pr_deployed_date) / 60 AS h,
    ROW_NUMBER() OVER (ORDER BY TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, m.pr_deployed_date)) AS rn,
    COUNT(*) OVER () AS c
  FROM project_pr_metrics m
  WHERE m.project_name IN (@projects)
    AND m.pr_deployed_date >= @from
    AND m.pr_deployed_date < @to
    AND m.first_commit_authored_date IS NOT NULL
    AND TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, m.pr_deployed_date) >= 0
    AND m.deployment_commit_id IN (SELECT deployment_commit_id FROM prod_deployments)
),
merged AS (
  SELECT
    TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, m.pr_merged_date) / 60 AS h,
    ROW_NUMBER() OVER (ORDER BY TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, m.pr_merged_date)) AS rn,
    COUNT(*) OVER () AS c
  FROM project_pr_metrics m
  WHERE m.project_name IN (@projects)
    AND m.pr_merged_date >= @from
    AND m.pr_merged_date < @to
    AND m.first_commit_authored_date IS NOT NULL
    AND TIMESTAMPDIFF(MINUTE, m.first_commit_authored_date, m.pr_merged_date) >= 0
)
SELECT
  d.p50 AS value,
  CAST(COALESCE(d.n, 0) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator,
  d.p85 AS p85_h,
  g.p50 AS to_merge_p50_h
FROM (
  SELECT
    MAX(CASE WHEN rn = CEIL(c * 0.5) THEN h END) AS p50,
    MAX(CASE WHEN rn = CEIL(c * 0.85) THEN h END) AS p85,
    MAX(c) AS n
  FROM deployed
) d
CROSS JOIN (
  SELECT MAX(CASE WHEN rn = CEIL(c * 0.5) THEN h END) AS p50
  FROM merged
) g
