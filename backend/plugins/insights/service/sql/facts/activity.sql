WITH
-- include: prod_deployments
,
-- include: attributed_prompts
,
project_commits AS (
  SELECT COUNT(DISTINCT c.sha) AS c
  FROM project_mapping pm
  JOIN repo_commits rc ON rc.repo_id = pm.row_id
  JOIN commits c ON c.sha = rc.commit_sha
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND c.authored_date >= @from
    AND c.authored_date < @to
),
project_prs AS (
  SELECT COUNT(*) AS c
  FROM project_mapping pm
  JOIN pull_requests p ON p.base_repo_id = pm.row_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'repos'
    AND p.created_date >= @from
    AND p.created_date < @to
),
project_pipelines AS (
  SELECT COUNT(*) AS c
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'cicd_scopes'
    AND cp.finished_date >= @from
    AND cp.finished_date < @to
),
project_deploys AS (
  SELECT COUNT(DISTINCT deployment_id) AS c
  FROM prod_deployments
  WHERE counted = 1
    AND finished >= @from
    AND finished < @to
),
project_issues AS (
  SELECT COUNT(DISTINCT i.id) AS c
  FROM project_mapping pm
  JOIN board_issues bi ON bi.board_id = pm.row_id
  JOIN issues i ON i.id = bi.issue_id
  WHERE pm.project_name IN (@projects)
    AND pm.`table` = 'boards'
    AND i.updated_date >= @from
    AND i.updated_date < @to
),
project_prompts AS (
  SELECT COUNT(*) AS c FROM attributed_prompts
),
counts AS (
  SELECT
    (SELECT c FROM project_commits) AS commits,
    (SELECT c FROM project_prs) AS prs,
    (SELECT c FROM project_pipelines) AS ci,
    (SELECT c FROM project_deploys) AS deploys,
    (SELECT c FROM project_issues) AS issues,
    (SELECT c FROM project_prompts) AS prompts
)
SELECT
  CAST(commits + prs + ci + deploys + issues + prompts AS DOUBLE) AS value,
  CAST(commits + prs + ci + deploys + issues + prompts AS SIGNED) AS n,
  NULL AS numerator,
  NULL AS denominator,
  CAST(commits AS DOUBLE) AS commits,
  CAST(prs AS DOUBLE) AS prs,
  CAST(ci AS DOUBLE) AS ci,
  CAST(deploys AS DOUBLE) AS deploys,
  CAST(issues AS DOUBLE) AS issues,
  CAST(prompts AS DOUBLE) AS prompts
FROM counts
