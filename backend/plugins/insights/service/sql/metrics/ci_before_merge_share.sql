WITH
-- include: merged_prs
,
green AS (
  SELECT pc.commit_sha AS sha, MIN(CASE WHEN cp.result = 'SUCCESS' THEN cp.finished_date END) AS first_green
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  JOIN cicd_pipeline_commits pc ON pc.pipeline_id = cp.id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.finished_date >= @from - INTERVAL 30 DAY
    AND cp.finished_date < @to
  GROUP BY pc.commit_sha
)
SELECT
  CAST(COALESCE(SUM(g.first_green <= m.merged_date), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(g.first_green <= m.merged_date), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM merged_prs m
LEFT JOIN green g ON g.sha = m.head_sha
