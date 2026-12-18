WITH
merged_28 AS (
  SELECT p.id
  FROM project_mapping pm
  JOIN pull_requests p ON p.base_repo_id = pm.row_id
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'repos'
    AND p.merged_date >= @now - INTERVAL 28 DAY
    AND p.merged_date < @now
),
ci_pr_stats AS (
  SELECT
    COUNT(*) AS n,
    COALESCE(SUM(EXISTS (
      SELECT 1
      FROM pull_request_commits prc
      JOIN cicd_pipeline_commits pc ON pc.commit_sha = prc.commit_sha
      JOIN cicd_pipelines cp ON cp.id = pc.pipeline_id
      JOIN project_mapping pm ON pm.row_id = cp.cicd_scope_id AND pm.`table` = 'cicd_scopes'
      WHERE prc.pull_request_id = m.id
        AND pm.project_name IN @projects
        AND cp.is_child = 0
        AND cp.finished_date < @now
    )), 0) AS hit
  FROM merged_28 m
)
SELECT
  'ci_on_pr_commits' AS check_name,
  CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit * 5 >= s.n * 4 THEN 'ok' ELSE 'partial' END AS status,
  CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0) AS value,
  s.n AS sample,
  NULL AS last_seen,
  '' AS note
FROM ci_pr_stats s
