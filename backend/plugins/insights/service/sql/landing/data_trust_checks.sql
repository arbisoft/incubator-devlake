WITH
-- include: attributed_prompts
,
git AS (
  SELECT MAX(c.committed_date) AS last_seen
  FROM project_mapping pm
  JOIN repo_commits rc ON rc.repo_id = pm.row_id
  JOIN commits c ON c.sha = rc.commit_sha
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'repos'
),
prs AS (
  SELECT MAX(GREATEST(p.created_date, COALESCE(p.merged_date, p.created_date), COALESCE(p.closed_date, p.created_date))) AS last_seen
  FROM project_mapping pm
  JOIN pull_requests p ON p.base_repo_id = pm.row_id
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'repos'
),
recent_issues AS (
  SELECT DISTINCT i.id
  FROM project_mapping pm
  JOIN board_issues bi ON bi.board_id = pm.row_id
  JOIN issues i ON i.id = bi.issue_id
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'boards'
    AND i.updated_date >= @from
    AND i.updated_date < @to
),
issue_stats AS (
  SELECT
    COUNT(*) AS n,
    COALESCE(SUM(EXISTS (SELECT 1 FROM issue_changelogs c WHERE c.issue_id = r.id)), 0) AS hit
  FROM recent_issues r
),
link_stats AS (
  SELECT
    COUNT(*) AS n,
    COALESCE(SUM(COALESCE(pr.deployment_commit_id, '') <> '' AND pr.pr_deployed_date IS NOT NULL), 0) AS hit
  FROM project_pr_metrics pr
  WHERE pr.project_name IN @projects
    AND pr.pr_merged_date >= @now - INTERVAL 28 DAY
    AND pr.pr_merged_date < @now
),
prompts_28 AS (
  SELECT ap.id, ap.ku
  FROM attributed_prompts ap
  WHERE ap.started_at >= @now - INTERVAL 28 DAY
),
account_emails AS (
  SELECT DISTINCT LOWER(TRIM(email)) AS e
  FROM accounts
  WHERE TRIM(COALESCE(email, '')) <> ''
),
identity_stats AS (
  SELECT COUNT(*) AS n, COALESCE(SUM(ae.e IS NOT NULL), 0) AS hit
  FROM prompts_28 x
  JOIN ai_prompts p ON p.id = x.id
  LEFT JOIN account_emails ae ON ae.e = LOWER(TRIM(p.user_email)) AND TRIM(COALESCE(p.user_email, '')) <> ''
),
repo_stats AS (
  SELECT COUNT(*) AS n, COALESCE(SUM(ku IS NOT NULL), 0) AS hit
  FROM prompts_28
),
landed AS (
  SELECT MAX(started_at) AS last_seen, COUNT(*) AS n
  FROM attributed_prompts
),
queue_stats AS (
  SELECT
    COUNT(*) AS n,
    COALESCE(SUM(cp.queued_duration_sec IS NOT NULL), 0) AS hit
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.finished_date >= @now - INTERVAL 28 DAY
    AND cp.finished_date < @now
),
aws AS (
  SELECT EXISTS (
    SELECT 1
    FROM project_mapping pm
    WHERE pm.project_name IN @projects
      AND pm.`table` = 'cicd_scopes'
      AND pm.row_id LIKE 'aws:%'
  ) AS present
),
coverage AS (
  SELECT
    COUNT(*) AS n,
    COALESCE(SUM(EXISTS (SELECT 1 FROM repo_commits rc WHERE rc.repo_id = pm.row_id)), 0) AS hit
  FROM project_mapping pm
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'repos'
),
sonar AS (
  SELECT COUNT(*) AS n, MAX(q.last_analysis_date) AS last_seen
  FROM project_mapping pm
  LEFT JOIN cq_projects q ON q.id = pm.row_id
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'cq_projects'
),
prod_stats AS (
  SELECT COUNT(*) AS n, MAX(cdc.finished_date) AS last_seen
  FROM project_mapping pm
  JOIN cicd_deployment_commits cdc ON cdc.cicd_scope_id = pm.row_id
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'cicd_scopes'
    AND cdc.result = 'SUCCESS'
    AND LOWER(cdc.environment) REGEXP @prod_pattern
    AND cdc.finished_date >= @now - INTERVAL 28 DAY
    AND cdc.finished_date < @now
),
merged_28 AS (
  SELECT p.id
  FROM project_mapping pm
  JOIN pull_requests p ON p.base_repo_id = pm.row_id
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'repos'
    AND p.merged_date >= @now - INTERVAL 28 DAY
    AND p.merged_date < @now
),
ci_shas AS (
  SELECT DISTINCT pc.commit_sha AS sha
  FROM project_mapping pm
  JOIN cicd_pipelines cp ON cp.cicd_scope_id = pm.row_id
  JOIN cicd_pipeline_commits pc ON pc.pipeline_id = cp.id
  WHERE pm.project_name IN @projects
    AND pm.`table` = 'cicd_scopes'
    AND cp.is_child = 0
    AND cp.finished_date >= @now - INTERVAL 58 DAY
    AND cp.finished_date < @now
),
ci_pr_stats AS (
  SELECT
    COUNT(*) AS n,
    COALESCE(SUM(EXISTS (
      SELECT 1
      FROM pull_request_commits prc
      JOIN ci_shas s ON s.sha = prc.commit_sha
      WHERE prc.pull_request_id = m.id
    )), 0) AS hit
  FROM merged_28 m
),
review_pr_stats AS (
  SELECT
    COUNT(*) AS n,
    COALESCE(SUM(EXISTS (SELECT 1 FROM pull_request_comments c WHERE c.pull_request_id = m.id)), 0) AS hit
  FROM merged_28 m
)
SELECT t.check_name, t.status, t.value, t.sample, t.last_seen, t.note
FROM (
  SELECT
    1 AS ord, 'git_commits_freshness' AS check_name,
    CASE
      WHEN g.last_seen IS NULL THEN 'missing'
      WHEN TIMESTAMPDIFF(MINUTE, g.last_seen, @now) <= 2 * 1440 THEN 'ok'
      WHEN TIMESTAMPDIFF(MINUTE, g.last_seen, @now) <= 14 * 1440 THEN 'stale'
      ELSE 'dead'
    END AS status,
    CAST(TIMESTAMPDIFF(MINUTE, g.last_seen, @now) AS DOUBLE) / 1440 AS value,
    CAST(0 AS SIGNED) AS sample, g.last_seen AS last_seen, '' AS note
  FROM git g
  UNION ALL
  SELECT
    2, 'pull_requests_freshness',
    CASE
      WHEN p.last_seen IS NULL THEN 'missing'
      WHEN TIMESTAMPDIFF(MINUTE, p.last_seen, @now) <= 2 * 1440 THEN 'ok'
      WHEN TIMESTAMPDIFF(MINUTE, p.last_seen, @now) <= 14 * 1440 THEN 'stale'
      ELSE 'dead'
    END,
    CAST(TIMESTAMPDIFF(MINUTE, p.last_seen, @now) AS DOUBLE) / 1440,
    0, p.last_seen, ''
  FROM prs p
  UNION ALL
  SELECT
    3, 'issue_changelogs_present',
    CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit * 5 >= s.n * 4 THEN 'ok' ELSE 'partial' END,
    CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0), s.n, NULL, ''
  FROM issue_stats s
  UNION ALL
  SELECT
    4, 'pr_deployment_link',
    CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit * 2 >= s.n THEN 'ok' ELSE 'partial' END,
    CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0), s.n, NULL, ''
  FROM link_stats s
  UNION ALL
  SELECT
    5, 'claude_identity_join',
    CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit * 10 >= s.n * 9 THEN 'ok' ELSE 'partial' END,
    CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0), s.n, NULL, ''
  FROM identity_stats s
  UNION ALL
  SELECT
    6, 'ci_queue_time',
    CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit * 5 >= s.n * 4 THEN 'ok' ELSE 'partial' END,
    CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0), s.n, NULL,
    CASE WHEN a.present = 0 THEN 'expected_without_aws' ELSE '' END
  FROM queue_stats s
  CROSS JOIN aws a
  UNION ALL
  SELECT
    7, 'otel_repo_attribution',
    CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit * 5 >= s.n * 4 THEN 'ok' ELSE 'partial' END,
    CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0), s.n, NULL, ''
  FROM repo_stats s
  UNION ALL
  SELECT
    8, 'claude_events_landed',
    CASE
      WHEN l.last_seen IS NULL THEN 'missing'
      WHEN TIMESTAMPDIFF(MINUTE, l.last_seen, @now) <= 2 * 1440 THEN 'ok'
      WHEN TIMESTAMPDIFF(MINUTE, l.last_seen, @now) <= 14 * 1440 THEN 'stale'
      ELSE 'dead'
    END,
    CAST(TIMESTAMPDIFF(MINUTE, l.last_seen, @now) AS DOUBLE) / 1440,
    l.n, l.last_seen, ''
  FROM landed l
  UNION ALL
  SELECT
    9, 'repo_scope_coverage',
    CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit = s.n THEN 'ok' ELSE 'partial' END,
    CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0), s.n, NULL, ''
  FROM coverage s
  UNION ALL
  SELECT
    10, 'sonar_freshness',
    CASE
      WHEN s.last_seen IS NULL THEN 'missing'
      WHEN TIMESTAMPDIFF(MINUTE, s.last_seen, @now) <= 7 * 1440 THEN 'ok'
      WHEN TIMESTAMPDIFF(MINUTE, s.last_seen, @now) <= 30 * 1440 THEN 'stale'
      ELSE 'dead'
    END,
    CAST(TIMESTAMPDIFF(MINUTE, s.last_seen, @now) AS DOUBLE) / 1440,
    s.n, s.last_seen, ''
  FROM sonar s
  UNION ALL
  SELECT
    11, 'production_deployments',
    CASE WHEN s.n = 0 THEN 'missing' ELSE 'ok' END,
    CAST(s.n AS DOUBLE), s.n, s.last_seen, ''
  FROM prod_stats s
  UNION ALL
  SELECT
    12, 'ci_on_pr_commits',
    CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit * 5 >= s.n * 4 THEN 'ok' ELSE 'partial' END,
    CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0), s.n, NULL, ''
  FROM ci_pr_stats s
  UNION ALL
  SELECT
    13, 'review_data',
    CASE WHEN s.n = 0 OR s.hit = 0 THEN 'missing' WHEN s.hit * 2 >= s.n THEN 'ok' ELSE 'partial' END,
    CAST(s.hit AS DOUBLE) / NULLIF(s.n, 0), s.n, NULL, ''
  FROM review_pr_stats s
) t
ORDER BY t.ord
