WITH
-- include: bots
,
-- include: merged_prs
,
-- include: ai_prs
,
-- include: incident_links
,
revert_prs AS (
  SELECT p.base_repo_id AS repo_id, p.title, p.merged_date, p.title LIKE 'Revert %' AS by_title
  FROM pull_requests p
  JOIN project_mapping pm ON pm.row_id = p.base_repo_id AND pm.`table` = 'repos'
  WHERE pm.project_name IN (@projects)
    AND p.merged_date >= @from
    AND p.merged_date < @from + INTERVAL 90 DAY
    AND (p.title LIKE 'Revert %' OR p.head_ref LIKE 'hotfix/%' OR p.head_ref LIKE 'revert-%')
),
reverted AS (
  SELECT m.id
  FROM merged_prs m
  JOIN pull_requests p ON p.id = m.id
  JOIN revert_prs rv ON rv.by_title = 1 AND INSTR(rv.title, p.title) > 0
  WHERE p.title <> ''
  GROUP BY m.id
  HAVING MAX(rv.merged_date > m.merged_date) = 1
),
first_review AS (
  SELECT m.id, MIN(c.created_date) AS first_at
  FROM merged_prs m
  JOIN pull_request_comments c ON c.pull_request_id = m.id
  WHERE c.type = 'REVIEW'
    AND c.created_date < @to
    AND c.account_id <> m.author_id
    AND c.account_id NOT LIKE '%:0'
    AND c.account_id NOT IN (SELECT id FROM bots)
  GROUP BY m.id
),
reworked AS (
  SELECT DISTINCT f.id
  FROM first_review f
  JOIN pull_request_commits prc ON prc.pull_request_id = f.id
  WHERE prc.commit_authored_date > f.first_at
    AND COALESCE(prc.commit_author_name, '') NOT LIKE '%[bot]%'
    AND COALESCE(prc.commit_author_email, '') NOT LIKE '%[bot]%'
),
deploy_repos AS (
  SELECT pm.row_id AS id, r.url
  FROM project_mapping pm
  LEFT JOIN repos r ON r.id = pm.row_id
  WHERE pm.project_name IN (@projects) AND pm.`table` = 'repos'
),
pr_deploy AS (
  SELECT
    m.id,
    cdc.result,
    LOWER(COALESCE(cdc.original_result, '')) IN ('cancelled', 'canceled', 'aborted', 'stopped') AS cancelled,
    cdc.finished_date,
    -- the project repo by id or else by URL, else the row's own repo when it is a known repo, else ''
    COALESCE(
      (SELECT dr.id FROM deploy_repos dr WHERE dr.id = cdc.repo_id LIMIT 1),
      (SELECT MIN(dr.id) FROM deploy_repos dr
        WHERE COALESCE(cdc.repo_url, '') <> ''
          AND dr.url IN (cdc.repo_url, CONCAT(cdc.repo_url, '.git'), TRIM(TRAILING '.git' FROM cdc.repo_url))),
      (SELECT r.id FROM repos r WHERE r.id = cdc.repo_id),
      ''
    ) AS repo_id,
    cdc.cicd_deployment_id AS deployment_id
  FROM merged_prs m
  JOIN project_pr_metrics pmx ON pmx.id = m.id AND pmx.project_name IN (@projects)
  JOIN cicd_deployment_commits cdc ON cdc.id = pmx.deployment_commit_id
  WHERE LOWER(cdc.environment) REGEXP @prod_pattern
),
project_prod AS (
  SELECT
    cdc.finished_date,
    COALESCE(
      (SELECT dr.id FROM deploy_repos dr WHERE dr.id = cdc.repo_id LIMIT 1),
      (SELECT MIN(dr.id) FROM deploy_repos dr
        WHERE COALESCE(cdc.repo_url, '') <> ''
          AND dr.url IN (cdc.repo_url, CONCAT(cdc.repo_url, '.git'), TRIM(TRAILING '.git' FROM cdc.repo_url))),
      (SELECT r.id FROM repos r WHERE r.id = cdc.repo_id),
      ''
    ) AS repo_id
  FROM cicd_deployment_commits cdc
  JOIN project_mapping pm ON pm.row_id = cdc.cicd_scope_id AND pm.`table` = 'cicd_scopes'
  WHERE pm.project_name IN (@projects)
    AND cdc.result = 'SUCCESS'
    AND LOWER(cdc.environment) REGEXP @prod_pattern
),
deploy_reverted AS (
  -- only the latest production deployment of the repo before the revert is flagged
  SELECT DISTINCT d.id
  FROM pr_deploy d
  CROSS JOIN native nt
  JOIN revert_prs x ON x.repo_id = d.repo_id AND x.merged_date > d.finished_date AND x.merged_date <= d.finished_date + INTERVAL 7 DAY
  WHERE nt.c = 0
    AND d.result = 'SUCCESS'
    AND d.repo_id <> ''
    AND NOT EXISTS (
      SELECT 1 FROM project_prod n
      WHERE n.repo_id = d.repo_id AND n.finished_date > d.finished_date AND n.finished_date < x.merged_date
    )
  UNION
  -- a deployment with no known repo is flagged when it is the latest of any repo before a revert in any project repo
  SELECT d.id
  FROM pr_deploy d
  CROSS JOIN native nt
  JOIN revert_prs x ON x.merged_date > d.finished_date AND x.merged_date <= d.finished_date + INTERVAL 7 DAY
  WHERE nt.c = 0
    AND d.result = 'SUCCESS'
    AND d.repo_id = ''
    -- only a revert that matched no deployment of its own repo falls back to the latest deployment of any repo
    AND NOT EXISTS (
      SELECT 1 FROM project_prod o
      WHERE o.repo_id = x.repo_id AND o.finished_date < x.merged_date AND o.finished_date >= x.merged_date - INTERVAL 7 DAY
    )
    AND NOT EXISTS (
      SELECT 1 FROM project_prod n
      WHERE n.finished_date > d.finished_date AND n.finished_date < x.merged_date
    )
),
pr_models AS (
  SELECT
    prc.pull_request_id AS id,
    COUNT(DISTINCT ap.models_used) AS n_models,
    MIN(ap.models_used) AS one_model
  FROM merged_prs m
  JOIN pull_request_commits prc ON prc.pull_request_id = m.id
  JOIN ai_commits ac ON ac.commit_sha = prc.commit_sha
  JOIN ai_prompts ap ON ap.id = ac.prompt_id
  WHERE ap.models_used IS NOT NULL
    AND ap.models_used <> ''
  GROUP BY prc.pull_request_id
)
SELECT
  m.id AS id,
  CAST(p.pull_request_key AS CHAR) AS pr_key,
  COALESCE(p.title, '') AS title,
  COALESCE(p.url, '') AS url,
  COALESCE(r.name, '') AS repo,
  a.id IS NOT NULL AS ai,
  CASE
    WHEN pm.id IS NULL THEN ''
    WHEN pm.n_models > 1 THEN 'mixed'
    WHEN pm.one_model LIKE '%,%' THEN 'mixed'
    ELSE pm.one_model
  END AS model,
  CASE
    WHEN pr.first_commit_authored_date IS NULL THEN NULL
    WHEN TIMESTAMPDIFF(MINUTE, pr.first_commit_authored_date, m.merged_date) < 0 THEN NULL
    ELSE CAST(TIMESTAMPDIFF(MINUTE, pr.first_commit_authored_date, m.merged_date) / 60 AS DOUBLE)
  END AS lead_time_h,
  CASE
    WHEN rd.id IS NOT NULL THEN 'failed_deployment'
    WHEN nt.c = 0 AND pd.result = 'FAILURE' AND pd.cancelled = 0 THEN 'failed_deployment'
    -- linked incidents replace the CI rule, as in change_failure_rate
    WHEN nt.c > 0 AND pd.result = 'SUCCESS' AND EXISTS (
      SELECT 1 FROM project_incident_deployment_relationships r
      WHERE r.project_name IN (@projects) AND r.deployment_id = pd.deployment_id
    ) THEN 'failed_deployment'
    WHEN dr.id IS NOT NULL THEN 'failed_deployment'
    WHEN rw.id IS NOT NULL THEN 'reworked'
    WHEN pd.id IS NULL OR pd.result <> 'SUCCESS' THEN 'not_deployed'
    ELSE 'clean'
  END AS outcome,
  CAST(COUNT(*) OVER () AS SIGNED) AS total
FROM merged_prs m
CROSS JOIN native nt
JOIN pull_requests p ON p.id = m.id
LEFT JOIN repos r ON r.id = p.base_repo_id
LEFT JOIN ai_prs a ON a.id = m.id
LEFT JOIN pr_models pm ON pm.id = m.id
LEFT JOIN project_pr_metrics pr ON pr.id = m.id AND pr.project_name IN (@projects)
LEFT JOIN reverted rd ON rd.id = m.id
LEFT JOIN reworked rw ON rw.id = m.id
LEFT JOIN pr_deploy pd ON pd.id = m.id
LEFT JOIN deploy_reverted dr ON dr.id = m.id
ORDER BY m.merged_date DESC, m.id
LIMIT @limit OFFSET @offset
