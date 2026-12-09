WITH
-- include: merged_prs
,
aws_scopes AS (
  SELECT pm.row_id AS scope_id
  FROM project_mapping pm
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND pm.row_id LIKE 'aws:%'
),
actions AS (
  SELECT a.connection_id, a.external_execution_id, a.provider, a.start_time, a.estimated_cost_usd
  FROM aws_scopes s
  JOIN _tool_aws_action_executions a ON s.scope_id = CONCAT('aws:AwsPipeline:', a.connection_id, ':', a.pipeline_arn)
),
action_cost AS (
  SELECT SUM(estimated_cost_usd) AS cost
  FROM actions
  WHERE start_time >= @from AND start_time < @to
),
codebuild_runs AS (
  SELECT DISTINCT connection_id, external_execution_id AS build_id
  FROM actions
  WHERE provider = 'CodeBuild' AND external_execution_id <> ''
),
build_cost AS (
  SELECT SUM(b.estimated_cost_usd) AS cost
  FROM codebuild_runs r
  JOIN _tool_aws_codebuild_builds b ON b.connection_id = r.connection_id AND b.build_id = r.build_id
  WHERE b.start_time >= @from AND b.start_time < @to
)
SELECT
  CAST(CASE
    WHEN (SELECT cost FROM action_cost) IS NULL AND (SELECT cost FROM build_cost) IS NULL THEN NULL
    ELSE COALESCE((SELECT cost FROM action_cost), 0) + COALESCE((SELECT cost FROM build_cost), 0)
  END AS DOUBLE) / NULLIF((SELECT COUNT(*) FROM merged_prs), 0) AS value,
  CAST((SELECT COUNT(*) FROM merged_prs) AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator
