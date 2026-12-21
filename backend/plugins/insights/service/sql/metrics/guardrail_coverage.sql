WITH aws_scopes AS (
  SELECT pm.row_id AS scope_id
  FROM project_mapping pm
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND pm.row_id LIKE 'aws:%'
),
per_pipeline AS (
  SELECT
    s.scope_id,
    MAX(a.category = 'Deploy') AS has_deploy,
    MAX(a.category = 'Test') AS has_test,
    MAX(a.category = 'Approval') AS has_approval
  FROM aws_scopes s
  JOIN _tool_aws_pipeline_actions a ON s.scope_id = CONCAT('aws:AwsPipeline:', a.connection_id, ':', a.pipeline_arn)
  GROUP BY s.scope_id
),
prod_scopes AS (
  SELECT DISTINCT cdc.cicd_scope_id AS scope_id
  FROM aws_scopes s
  JOIN cicd_deployment_commits cdc ON cdc.cicd_scope_id = s.scope_id
  WHERE cdc.result = 'SUCCESS'
    AND cdc.finished_date < @to
    AND LOWER(cdc.environment) REGEXP @prod_pattern
),
deploying AS (
  SELECT p.has_test = 1 AND p.has_approval = 1 AS covered
  FROM per_pipeline p
  LEFT JOIN prod_scopes d ON d.scope_id = p.scope_id
  WHERE p.has_deploy = 1 OR d.scope_id IS NOT NULL
)
SELECT
  CAST(COALESCE(SUM(covered), 0) AS DOUBLE) / NULLIF(COUNT(*), 0) AS value,
  CAST(COUNT(*) AS SIGNED) AS n,
  CAST(COALESCE(SUM(covered), 0) AS DOUBLE) AS numerator,
  CAST(COUNT(*) AS DOUBLE) AS denominator
FROM deploying
